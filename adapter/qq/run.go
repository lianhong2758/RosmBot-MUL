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

// runtime 只属于一个机器人，配置加载后不再修改。
type runtime struct {
	api     apiClient
	seqMu   sync.Mutex
	replies map[string]replySeq
	sweep   time.Time
	mu      sync.RWMutex
	ready   EventReady
	online  bool
	cancel  context.CancelFunc
	done    chan struct{}
}

func (c *Config) GetReady() EventReady {
	c.mu.RLock()
	defer c.mu.RUnlock()
	r := c.ready
	if r.User != nil {
		u := *r.User
		r.User = &u
	}
	return r
}

func (c *Config) AtMe() string {
	if u := c.GetReady().User; u != nil {
		return "<@!" + u.ID + ">"
	}
	return ""
}

func (c *Config) Connected() bool { c.mu.RLock(); defer c.mu.RUnlock(); return c.online }

func (c *Config) Start() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loadErr != nil {
		return c.loadErr
	}
	if c.done != nil {
		return errors.New("qq: already started")
	}
	if c.BotCard == nil || c.BotToken.AppId == "" || c.BotToken.AppSecret == "" {
		return errors.New("qq: missing BotCard, AppId or AppSecret")
	}
	for _, v := range c.IntentsNum {
		if v >= 32 {
			return errors.New("qq: invalid intent")
		}
		c.Intents |= 1 << v
	}
	c.BotID = c.BotToken.AppId
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.done = make(chan struct{})
	go c.serve(ctx)
	return nil
}

func (c *Config) Run() {
	if err := c.Start(); err != nil {
		log.Error(err)
		return
	}
	<-c.done
}

func (c *Config) Close() error {
	c.mu.RLock()
	cancel, done := c.cancel, c.done
	c.mu.RUnlock()
	if cancel != nil {
		cancel()
		<-done
	}
	return nil
}

func (c *Config) serve(ctx context.Context) {
	defer close(c.done)
	defer c.cancel()
	var session sessionState
	for delay := time.Second; ctx.Err() == nil; delay = min(30*time.Second, delay*2) {
		err := c.connect(ctx, &session)
		c.mu.Lock()
		if c.online {
			delay = time.Second
			c.online = false
			adapter.Delete(c)
		}
		c.mu.Unlock()
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, errGatewayDisabled) {
			log.Error(err)
			return
		}
		log.Warnf("[qq] 网关断开 %v，%v 后重试", err, delay)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func (c *Config) register(r EventReady) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ready = r
	c.online = true
	adapter.RegisterBot(c)
	select {
	case rosm.MULChan <- c.MUL:
	default:
	}
}
