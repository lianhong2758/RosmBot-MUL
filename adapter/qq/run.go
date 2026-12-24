package qq

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/adapter"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	log "github.com/sirupsen/logrus"
)

var _ rosm.Adapter = (*Service)(nil)
var _ rosm.Bot = (*Bot)(nil)

// Service 负责网关生命周期，Bot 负责账号状态、API 和发送。
type Service struct {
	*Bot
	loadErr error
	cancel  context.CancelFunc
	done    chan struct{}
	closed  bool
}

type Bot struct {
	Config
	rosm.Binding
	api     apiClient
	seqMu   sync.Mutex
	replies map[string]replySeq
	sweep   time.Time
	mu      sync.RWMutex
	ready   EventReady
	online  bool
}

func (c *Bot) GetReady() EventReady {
	c.mu.RLock()
	defer c.mu.RUnlock()
	r := c.ready
	if r.User != nil {
		u := *r.User
		r.User = &u
	}
	return r
}

func (c *Bot) AtMe() string {
	if u := c.GetReady().User; u != nil {
		return "<@!" + u.ID + ">"
	}
	return ""
}

func (c *Bot) Connected() bool { c.mu.RLock(); defer c.mu.RUnlock(); return c.online }

func (c *Service) Start() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loadErr != nil {
		return c.loadErr
	}
	if c.done != nil {
		return errors.New("qq: already started")
	}
	if c.closed {
		return errors.New("qq: service closed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.done = make(chan struct{})
	go c.serve(ctx)
	return nil
}

func (c *Service) Run() {
	if err := c.Start(); err != nil {
		log.Error(err)
		return
	}
	<-c.done
}

func (c *Service) Close() error {
	c.mu.Lock()
	c.closed = true
	cancel, done := c.cancel, c.done
	c.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
	return nil
}

func (c *Service) serve(ctx context.Context) {
	defer close(c.done)
	defer c.cancel()
	var session sessionState
	var disconnectedAt time.Time
	for delay := time.Second; ctx.Err() == nil; delay = min(30*time.Second, delay*2) {
		err := c.connect(ctx, &session, disconnectedAt)
		c.mu.Lock()
		wasOnline := c.online
		if wasOnline {
			disconnectedAt = time.Now()
			delay = time.Second
			c.online = false
			adapter.Delete(c.Bot)
		}
		c.mu.Unlock()
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, errGatewayDisabled) {
			log.Error(err)
			return
		}
		switch {
		case errors.Is(err, errReconnectRequested):
			log.Infof("[qq] 网关请求重连 AppID=%s，%s 后重试", c.BotToken.AppId, delay)
		case wasOnline:
			log.Warnf("[qq] 网关连接中断 AppID=%s，%s 后重试，原因=%v", c.BotToken.AppId, delay, err)
		default:
			log.Warnf("[qq] 网关连接失败 AppID=%s，%s 后重试，原因=%v", c.BotToken.AppId, delay, err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func (c *Service) register(r EventReady) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ready = r
	c.online = true
	adapter.RegisterBot(c.Bot)
}
