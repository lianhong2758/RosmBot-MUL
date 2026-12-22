package ob11

import "sync"

// 缓冲通道只投递一次，不关闭，避免超时和迟到响应发生冲突。
type pendingCalls struct {
	mu    sync.Mutex
	calls map[uint64]chan APIResponse
}

func (p *pendingCalls) register(id uint64) <-chan APIResponse {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.calls == nil {
		p.calls = make(map[uint64]chan APIResponse)
	}
	ch := make(chan APIResponse, 1)
	p.calls[id] = ch
	return ch
}

func (p *pendingCalls) remove(id uint64) {
	p.mu.Lock()
	delete(p.calls, id)
	p.mu.Unlock()
}

func (p *pendingCalls) resolve(r APIResponse) {
	p.mu.Lock()
	ch := p.calls[r.Echo]
	delete(p.calls, r.Echo)
	p.mu.Unlock()
	if ch != nil {
		ch <- r
	}
}
