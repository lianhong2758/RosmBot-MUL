// Package local 提供浏览器内的本地消息测试平台。
package local

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/lianhong2758/RosmBot-MUL/adapter"
	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	log "github.com/sirupsen/logrus"
)

const BotType = "local"

type Config struct {
	Enabled bool     `json:"enabled"`
	Address string   `json:"address"`
	BotID   string   `json:"bot_id"`
	Master  []string `json:"master_id"`
}

func DefaultConfig() Config {
	return Config{Enabled: true, Address: "127.0.0.1:8080", BotID: "local-bot", Master: []string{"10000"}}
}

type Bot struct {
	config    Config
	card      rosm.BotCard
	lifecycle sync.Mutex
	server    *http.Server
	url       string
	closed    bool
	done      chan struct{}
	lifetime  context.Context
	cancel    context.CancelFunc
	hub       eventHub
	media     mediaStore
	active    chan struct{}
}

var _ rosm.Boter = (*Bot)(nil)

// NewConfig 读取或创建 config 下的配置文件，不在包初始化时启动服务。
func NewConfig(filename string) (*Bot, error) {
	cfg := DefaultConfig()
	if err := rosm.LoadBotConfig(filename, &cfg); err != nil {
		return nil, err
	}
	return New(cfg)
}

func New(cfg Config) (*Bot, error) {
	host, _, err := net.SplitHostPort(cfg.Address)
	if err != nil {
		return nil, fmt.Errorf("local address: %w", err)
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return nil, fmt.Errorf("local adapter must bind a loopback IP, e.g. 127.0.0.1:8080")
	}
	if !validID(cfg.BotID) {
		return nil, fmt.Errorf("invalid local bot_id")
	}
	for _, id := range cfg.Master {
		if !validID(id) {
			return nil, fmt.Errorf("invalid local master_id")
		}
	}
	cfg.Master = slices.Clone(cfg.Master)
	lifetime, cancel := context.WithCancel(context.Background())
	return &Bot{lifetime: lifetime, cancel: cancel, config: cfg, card: rosm.BotCard{MUL: rosm.MUL{BotType: BotType, BotID: cfg.BotID}, Master: slices.Clone(cfg.Master)}, done: make(chan struct{}), active: make(chan struct{}, 32)}, nil
}

func (bot *Bot) Card() *rosm.BotCard { return &bot.card }

func (bot *Bot) URL() string {
	bot.lifecycle.Lock()
	defer bot.lifecycle.Unlock()
	return bot.url
}

// Start 须在 rosm.Listen 已运行后调用。注册握手确保插件数据库已建表。
func (bot *Bot) Start() error {
	bot.lifecycle.Lock()
	defer bot.lifecycle.Unlock()
	if bot.closed {
		return fmt.Errorf("local adapter is closed")
	}
	if bot.server != nil {
		return fmt.Errorf("local adapter already started")
	}
	if !bot.config.Enabled {
		return nil
	}
	listener, err := net.Listen("tcp", bot.config.Address)
	if err != nil {
		return err
	}
	bot.url = "http://" + listener.Addr().String()
	bot.server = &http.Server{Handler: bot.handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	adapter.AddNewBot(bot)
	go func() {
		if err := bot.server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Errorf("[local] HTTP server: %v", err)
		}
	}()
	log.Infof("[local] 浏览器测试页面: %s", bot.url)
	return nil
}

func (bot *Bot) Run() {
	if err := bot.Start(); err != nil {
		log.Errorf("[local] 启动失败: %v", err)
	}
}

func (bot *Bot) Close() error {
	bot.lifecycle.Lock()
	defer bot.lifecycle.Unlock()
	if bot.closed {
		return nil
	}
	bot.closed = true
	bot.cancel()
	close(bot.done)
	if bot.server == nil {
		return nil
	}
	adapter.Delete(bot)
	return bot.server.Close()
}

func (bot *Bot) OnlyMaster(ctx *rosm.Ctx) bool {
	return ctx != nil && slices.Contains(bot.card.Master, ctx.User.ID)
}

func (bot *Bot) OnlyOverHost(ctx *rosm.Ctx) bool {
	return bot.OnlyMaster(ctx) || roleOf(ctx) == "owner"
}
func (bot *Bot) OnlyOverAdministrator(ctx *rosm.Ctx) bool {
	return bot.OnlyOverHost(ctx) || roleOf(ctx) == "admin"
}
func (bot *Bot) OnlyReply(ctx *rosm.Ctx) bool {
	if ctx == nil {
		return false
	}
	return ctx.ReplyID != ""
}

func roleOf(ctx *rosm.Ctx) string {
	if ctx == nil {
		return ""
	}
	return ctx.User.Role
}

func (bot *Bot) GetPortraitURI(*rosm.Ctx) string { return bot.URL() + "/avatar.png" }

func (bot *Bot) BotSend(ctx *rosm.Ctx, segments ...message.MessageSegment) rosm.H {
	if ctx == nil || len(segments) == 0 {
		return rosm.H{"code": "1", "state": "empty message or context"}
	}
	select {
	case <-bot.done:
		return rosm.H{"code": "1", "state": "local adapter closed"}
	default:
	}
	entry := Entry{ID: uuid.NewString(), Direction: "bot", Time: time.Now(), UserID: bot.card.BotID, UserName: "RosmBot", GroupID: ctx.GroupID, GuildID: ctx.GuildID, ReplyTo: ctx.MessageID}
	entry.Segments = bot.prepareSegments(ctx, segments)
	bot.hub.publish(packet{Kind: "message", Message: &entry})
	return rosm.H{"id": entry.ID, "code": "0", "state": "ok"}
}

func (bot *Bot) BotSendCustom(ctx *rosm.Ctx, value any) rosm.H {
	switch segments := value.(type) {
	case message.Message:
		return bot.BotSend(ctx, segments...)
	case []message.MessageSegment:
		return bot.BotSend(ctx, segments...)
	default:
		return bot.BotSend(ctx, message.Text(value))
	}
}
