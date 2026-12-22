package rosm

import (
	"slices"
	"sync"
)

type nextWaiter struct {
	rules  []Rule
	block  bool
	result chan *Ctx
}

var nextEvents = struct {
	sync.RWMutex
	byType map[EventType][]*nextWaiter
}{byType: make(map[EventType][]*nextWaiter)}

// GetNext 按注册顺序等待一个匹配事件。投递后自动注销并关闭通道。
// 调用方只应接收，注册后请 defer stop()，以便超时或提前返回时取消等待。
// stop 可重复调用。block 为 true 时，成功投递会阻止后续匹配。
func (ctx *Ctx) GetNext(types EventType, block bool, rs ...Rule) (chan *Ctx, func()) {
	w := &nextWaiter{rules: slices.Clone(rs), block: block, result: make(chan *Ctx, 1)}
	nextEvents.Lock()
	nextEvents.byType[types] = append(nextEvents.byType[types], w)
	nextEvents.Unlock()
	return w.result, func() { w.finish(types, nil) }
}

// 取消和投递共用同一临界区，只有成功移除等待者的一方可以关闭通道。
func (w *nextWaiter) finish(types EventType, event *Ctx) bool {
	nextEvents.Lock()
	defer nextEvents.Unlock()
	list := nextEvents.byType[types]
	i := slices.Index(list, w)
	if i < 0 {
		return false
	}
	if len(list) == 1 {
		delete(nextEvents.byType, types)
	} else {
		nextEvents.byType[types] = slices.Delete(list, i, i+1)
	}
	if event != nil {
		// 每个等待者只投递一次，容量为 1，无需等待接收方。
		w.result <- event
	}
	close(w.result)
	return true
}

func (ctx *Ctx) sendNext(types EventType) bool {
	nextEvents.RLock()
	list := slices.Clone(nextEvents.byType[types])
	nextEvents.RUnlock()
	// 规则可以调用插件代码，必须在锁外执行。
	for _, w := range list {
		if rulePass(ctx, w.rules...) && w.finish(types, ctx) && w.block {
			return true
		}
	}
	return false
}
