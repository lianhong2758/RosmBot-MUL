package rosm

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/message"
)

// Ctx 属于一次事件分发。通过指针传递，不要复制已使用的 Ctx。
type Ctx struct {
	Event
	MatchResult
	Bot    Bot
	engine *Engine
	parent context.Context
	state  sync.Map
	reply  *replyCache
	denied Permission
	on     bool
}

// Event 保存平台归一化后的事件。Raw 仅供平台特有功能读取。
type Event struct {
	Type           EventType
	PlatformType   string
	NoticeType     string
	MessageID      string
	Message        message.Message
	ReplyMessageID string
	ReplyMessage   message.Message
	Text           string
	GroupID        string
	GuildID        string
	GroupName      string
	User           User
	AtList         []string
	IsAtMe         bool
	IsPrivate      bool
	Time           time.Time
	Raw            any
}

type User struct {
	ID       string
	Name     string
	Nickname string
	Role     string
	Avatar   string
}

func NewCtx(bot Bot, event Event) *Ctx {
	if event.Text == "" && len(event.Message) > 0 {
		text, ids := MatchText(event.Message, nil)
		event.Text = strings.TrimLeft(text, " ")
		if len(ids) > 0 {
			event.AtList = ids
		}
	}
	if event.Type == "" {
		event.Type = "message"
	}
	if event.Time.IsZero() {
		event.Time = time.Now()
	}
	if strings.HasPrefix(event.GroupID, "-") {
		event.IsPrivate = true
	}
	ctx := &Ctx{Bot: bot, Event: event}
	if event.ReplyMessageID != "" {
		ctx.reply = new(replyCache)
	}
	if b, ok := bot.(interface{ Engine() *Engine }); ok {
		ctx.engine = b.Engine()
	}
	return ctx
}

func (ctx *Ctx) Context() context.Context {
	if ctx.parent == nil {
		return context.Background()
	}
	return ctx.parent
}

func (ctx *Ctx) Done() <-chan struct{} { return ctx.Context().Done() }

func (ctx *Ctx) Err() error { return ctx.Context().Err() }

// WithContext 保留事件，创建独立的匹配和临时状态。
func (ctx *Ctx) WithContext(parent context.Context) *Ctx {
	return &Ctx{engine: ctx.engine, Bot: ctx.Bot, Event: ctx.Event, parent: parent, reply: ctx.reply}
}

func (ctx *Ctx) Card() *BotCard { return ctx.Bot.Card() }

func (ctx *Ctx) engineOf() *Engine {
	if ctx.engine != nil {
		return ctx.engine
	}
	return Default
}
