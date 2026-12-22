package ob11

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
	log "github.com/sirupsen/logrus"
)

// Service 管理 WS 或 WSS 生命周期。每个已握手账号独立实现 rosm.Bot。
type Service struct {
	rosm.Binding
	cfg     Config
	driver  Driver
	ctx     context.Context
	cancel  context.CancelFunc
	mu      sync.Mutex
	bots    map[int64]*Bot
	started bool
	wg      sync.WaitGroup
	stop    func() error
}

func New(cfg Config) (*Service, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	cfg.Master = slices.Clone(cfg.Master)
	var driver Driver
	if cfg.Types == WS {
		driver = NewWebSocketClient(cfg.URL, cfg.Token)
	} else {
		driver = NewWebSocketServer(16, cfg.URL, cfg.Token)
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{ctx: ctx, cancel: cancel, cfg: cfg, driver: driver, bots: make(map[int64]*Bot)}, nil
}

// Start 启动 WS 后台拨号或同步绑定 WSS 监听地址，返回时不保证账号已上线。
func (s *Service) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil {
		return s.ctx.Err()
	}
	if s.started {
		return errors.New("ob11: already started")
	}
	stop, err := s.driver.start(s)
	if err != nil {
		return err
	}
	s.stop = stop
	s.started = true
	return nil
}

func (s *Service) Run() {
	if err := s.Start(); err != nil {
		log.Error("[ob11] ", err)
		return
	}
	<-s.ctx.Done()
	s.Close()
}

func (s *Service) Close() error {
	s.mu.Lock()
	s.cancel()
	stop := s.stop
	s.stop = nil
	s.mu.Unlock()
	var err error
	if stop != nil {
		err = stop()
	}
	s.wg.Wait()
	return err
}

func (s *Service) Connected() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.bots) > 0 && s.ctx.Err() == nil
}

func (s *Service) Bot(id int64) (*Bot, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.bots[id]
	return b, ok
}
