package rosm

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"

	log "github.com/sirupsen/logrus"
)

// Engine 是一次运行的资源所有者。先注册插件和适配器，再启动。
type Engine struct {
	// ConfigPath 在初始化前设置，留空时沿用内存配置。
	ConfigPath                   string
	Registry                     *Registry
	dispatcher                   Dispatcher
	adapters                     AdapterManager
	db                           *model
	next                         *waiters
	ctx                          context.Context
	cancel                       context.CancelFunc
	lifecycle                    sync.Mutex
	initialized, started, closed bool
	active                       []*PluginNode
	gate                         sync.Mutex
	accepting                    bool
	wg                           sync.WaitGroup
}

var Default = NewEngine()

func NewEngine() *Engine {
	r := NewRegistry()
	r.response = registerResponse(r)
	ctx, cancel := context.WithCancel(context.Background())
	return &Engine{Registry: r, dispatcher: Dispatcher{r}, db: newModel(), ctx: ctx, cancel: cancel, next: &waiters{byType: make(map[EventType][]*nextWaiter)}}
}

func (e *Engine) Use(a Adapter) error {
	e.lifecycle.Lock()
	defer e.lifecycle.Unlock()
	if e.closed || e.started {
		return errors.New("rosm: cannot add adapter after start")
	}
	if err := e.adapters.Use(a); err != nil {
		return err
	}
	if b, ok := a.(interface{ BindEngine(*Engine) }); ok {
		b.BindEngine(e)
	}
	return nil
}

func (e *Engine) Init() error { e.lifecycle.Lock(); defer e.lifecycle.Unlock(); return e.init() }

func (e *Engine) init() error {
	if e.closed {
		return errors.New("rosm: engine closed")
	}
	if e.initialized {
		return nil
	}
	if e == Default || e.ConfigPath != "" {
		if err := loadFrameworkConfig(e.ConfigPath); err != nil {
			return err
		}
	}
	for _, p := range e.Registry.ordered {
		if p.Folder() == "" {
			if p.meta.Config != nil || p.meta.SettingsDB != "" {
				return fmt.Errorf("rosm: plugin %s requires DataFolder for Config or SettingsDB", p.Name())
			}
			continue
		}
		if err := os.MkdirAll(p.Folder(), 0755); err != nil {
			return err
		}
		if p.meta.Config != nil {
			if err := p.LoadConfig(); err != nil {
				return fmt.Errorf("config %s: %w", p.meta.Name, err)
			}
		}
	}
	if err := e.Registry.build(config.CmdStar); err != nil {
		return err
	}
	if err := e.db.open(e.ResponsePlugin().Folder()+"settings.db", e.Registry); err != nil {
		return err
	}
	e.initialized = true
	for _, p := range e.Registry.ordered {
		e.active = append(e.active, p)
		if p.start != nil {
			if err := p.start(); err != nil {
				return errors.Join(fmt.Errorf("start %s: %w", p.meta.Name, err), e.close())
			}
		}
	}
	e.gate.Lock()
	e.accepting = true
	e.gate.Unlock()
	return nil
}

func (e *Engine) Start() error {
	e.lifecycle.Lock()
	defer e.lifecycle.Unlock()
	if e.started {
		return errors.New("rosm: already started")
	}
	if err := e.init(); err != nil {
		return errors.Join(err, e.close())
	}
	if err := e.adapters.Start(); err != nil {
		return errors.Join(err, e.close())
	}
	e.started = true
	return nil
}

func (e *Engine) Run(ctx context.Context) error {
	if err := e.Start(); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
	case <-e.ctx.Done():
	}
	return e.Close()
}

func (e *Engine) Close() error { e.lifecycle.Lock(); defer e.lifecycle.Unlock(); return e.close() }

func (e *Engine) close() error {
	if e.closed {
		return nil
	}
	e.closed = true
	e.gate.Lock()
	e.accepting = false
	e.cancel()
	e.gate.Unlock()
	e.next.close()
	err := e.adapters.Close()
	e.wg.Wait()
	for i := len(e.active) - 1; i >= 0; i-- {
		if f := e.active[i].close; f != nil {
			err = errors.Join(err, f())
		}
	}
	if e.initialized {
		err = errors.Join(err, e.db.close())
	}
	return err
}

func (e *Engine) Dispatch(ctx *Ctx) {
	kind := ctx.Type
	if kind == "" {
		kind = "message"
	}
	e.dispatch(ctx, kind, true)
}

func (e *Engine) dispatch(ctx *Ctx, kind EventType, incoming bool) bool {
	e.gate.Lock()
	if e.ctx.Err() != nil {
		e.gate.Unlock()
		return false
	}
	ready := e.accepting
	e.wg.Add(1)
	e.gate.Unlock()
	defer e.wg.Done()
	ctx.engine = e
	// Next 投递后上下文属于接收者，不能在返回时改写或取消连接上下文。
	if ctx.parent == nil {
		ctx.parent = e.ctx
	}
	if incoming && kind == "message" && ctx.Bot != nil {
		ctx.logReceived()
	}
	// 允许独立适配器在未启动插件时投递 Next，禁止访问未就绪的数据库。
	if !ready {
		return (kind == "message" && ctx.sendNext(AllMessage)) || ctx.sendNext(kind)
	}
	return e.dispatcher.run(ctx, kind, incoming)
}

// 旧入口同步完成建表，注册账号不再依赖监听协程。
func RosmInit() {
	if err := Default.Init(); err != nil {
		log.Error(err)
	}
}

func Listen() { RosmInit() }
