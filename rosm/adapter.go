package rosm

import (
	"errors"
	"fmt"
	"sync"
)

// Adapter 是连接服务，一个服务可以注册多个 Bot。
type Adapter interface {
	Start() error
	Close() error
}

// Binding 在启动前绑定分发目标。独立运行的适配器使用默认引擎。
type Binding struct{ engine *Engine }

func (b *Binding) BindEngine(e *Engine) { b.engine = e }

func (b Binding) Engine() *Engine {
	if b.engine == nil {
		return Default
	}
	return b.engine
}

type AdapterManager struct {
	mu              sync.Mutex
	adapters        []Adapter
	started, closed bool
}

func (m *AdapterManager) Use(a Adapter) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a == nil || m.started || m.closed {
		return errors.New("rosm: invalid adapter or manager already started")
	}
	m.adapters = append(m.adapters, a)
	return nil
}

func (m *AdapterManager) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.started || m.closed {
		return errors.New("rosm: manager already started or closed")
	}
	m.started = true
	for i, a := range m.adapters {
		if err := a.Start(); err != nil {
			return errors.Join(fmt.Errorf("start %T: %w", a, err), m.closeThrough(i))
		}
	}
	return nil
}

func (m *AdapterManager) closeThrough(i int) (err error) {
	m.closed = true
	for ; i >= 0; i-- {
		err = errors.Join(err, m.adapters[i].Close())
	}
	return err
}

func (m *AdapterManager) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil
	}
	return m.closeThrough(len(m.adapters) - 1)
}
