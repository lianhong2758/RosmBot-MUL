package rosm

import (
	"slices"
	"sync"
)

type nextWaiter struct {
	owner  *waiters
	kinds  []EventType
	rules  []Rule
	block  bool
	result chan *Ctx
}

type waiters struct {
	closed bool
	sync.RWMutex
	byType map[EventType][]*nextWaiter
}

// GetNext 按注册顺序等待一个匹配事件。投递后自动注销并关闭通道。
// 调用方只应接收，注册后请 defer stop()，以便超时或提前返回时取消等待。
// stop 可重复调用。block 为 true 时，成功投递会阻止后续匹配。
func (ctx *Ctx) GetNext(types EventType, block bool, rs ...Rule) (chan *Ctx, func()) {
	return ctx.getNext([]EventType{types}, block, rs...)
}

// 同一等待者可接收多类事件，投递时原子注销所有注册。
func (ctx *Ctx) getNext(kinds []EventType, block bool, rs ...Rule) (chan *Ctx, func()) {
	pool := ctx.engineOf().next
	w := &nextWaiter{owner: pool, kinds: kinds, rules: slices.Clone(rs), block: block, result: make(chan *Ctx, 1)}
	pool.Lock()
	if pool.closed {
		pool.Unlock()
		close(w.result)
		return w.result, func() {}
	}
	for _, kind := range kinds {
		pool.byType[kind] = append(pool.byType[kind], w)
	}
	pool.Unlock()
	return w.result, func() { w.finish(nil) }
}

// 取消和投递共用同一临界区，只有成功移除等待者的一方可以关闭通道。
func (w *nextWaiter) finish(event *Ctx) bool {
	pool := w.owner
	pool.Lock()
	defer pool.Unlock()
	for _, types := range w.kinds {
		list := pool.byType[types]
		i := slices.Index(list, w)
		if i < 0 {
			return false
		}
		if len(list) == 1 {
			delete(pool.byType, types)
		} else {
			pool.byType[types] = slices.Delete(list, i, i+1)
		}
	}
	if event != nil {
		// 每个等待者只投递一次，容量为 1，无需等待接收方。
		w.result <- event
	}
	close(w.result)
	return true
}

func (ctx *Ctx) sendNext(types EventType) bool {
	pool := ctx.engineOf().next
	pool.RLock()
	list := slices.Clone(pool.byType[types])
	pool.RUnlock()
	// 规则可以调用插件代码，必须在锁外执行。
	for _, w := range list {
		if rulePass(ctx, w.rules...) && w.finish(ctx) && w.block {
			return true
		}
	}
	return false
}

func (w *waiters) close() {
	w.Lock()
	defer w.Unlock()
	w.closed = true
	for kind, list := range w.byType {
		for _, wait := range list {
			if wait.kinds[0] == kind {
				close(wait.result)
			}
		}
	}
	clear(w.byType)
}
