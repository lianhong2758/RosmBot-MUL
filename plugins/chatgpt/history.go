package chatgpt

import (
	"container/list"
	"crypto/sha256"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

const (
	maxTurns        = 12
	maxSessions     = 512
	maxSessionBytes = 64 << 10
	historyTTL      = 15 * time.Minute
)

type turnPair struct{ question, answer, taskID string }
type historyID struct {
	model, effort, preset string
	content               [32]byte
}
type history struct {
	key     rosm.SessionKey
	id      historyID
	expires time.Time
	turns   []turnPair
}
type historyStore struct {
	sync.Mutex
	lru   list.List
	items map[rosm.SessionKey]*list.Element
}

var cache = historyStore{items: make(map[rosm.SessionKey]*list.Element)}

func (c *historyStore) remove(e *list.Element) {
	if e != nil {
		delete(c.items, e.Value.(*history).key)
		c.lru.Remove(e)
	}
}

func (c *historyStore) reset(key rosm.SessionKey) { c.Lock(); defer c.Unlock(); c.remove(c.items[key]) }

func (c *historyStore) prune() {
	now := time.Now()
	for e := c.lru.Back(); e != nil; e = c.lru.Back() {
		if c.lru.Len() <= maxSessions && now.Before(e.Value.(*history).expires) {
			break
		}
		c.remove(e)
	}
}

// 缓存中的轮次只读，发送时重新构造请求，不保留工具载荷或重复的系统提示词。
func (c *historyStore) get(key rosm.SessionKey, id historyID) []turnPair {
	c.Lock()
	defer c.Unlock()
	c.prune()
	if e := c.items[key]; e != nil {
		h := e.Value.(*history)
		if h.id == id {
			return h.turns
		}
		c.remove(e)
	}
	return nil
}

// 限制单轮占用，首尾均保留，避免切开 UTF-8 字符。
func historyExcerpt(s string, limit int) string {
	if len(s) <= limit {
		return strings.Clone(s)
	}
	const gap = "…[已裁剪]…"
	left := (limit - len(gap)) / 2
	right := len(s) - left
	for left > 0 && !utf8.RuneStart(s[left]) {
		left--
	}
	for right < len(s) && !utf8.RuneStart(s[right]) {
		right++
	}
	return s[:left] + gap + s[right:]
}

func (c *historyStore) save(key rosm.SessionKey, id historyID, old []turnPair, q, a, taskID string) {
	if taskID == "" && len(old) > 0 {
		taskID = old[len(old)-1].taskID
	}
	const budget = maxSessionBytes / 2
	q = historyExcerpt(q, max(budget/2, budget-len(a)))
	a = historyExcerpt(a, budget-len(q))
	left := maxSessionBytes - len(q) - len(a) - len(taskID)
	start := len(old)
	for start > 0 && len(old)-start < maxTurns-1 {
		t := old[start-1]
		left -= len(t.question) + len(t.answer) + len(t.taskID)
		if left < 0 {
			break
		}
		start--
	}
	turns := make([]turnPair, len(old)-start+1)
	copy(turns, old[start:])
	turns[len(turns)-1] = turnPair{q, a, taskID}
	c.Lock()
	defer c.Unlock()
	c.remove(c.items[key])
	c.items[key] = c.lru.PushFront(&history{key, id, time.Now().Add(historyTTL), turns})
	c.prune()
}

func historyKey(cfg chatConfig, name, system string) historyID {
	return historyID{cfg.Mode, cfg.ReasoningEffort, name, sha256.Sum256([]byte(system))}
}

// 空闲期间也要释放过期对话。关闭插件时停止清理并释放剩余缓存。
func (c *historyStore) startCleanup() func() {
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				c.Lock()
				c.prune()
				c.Unlock()
			case <-stop:
				c.Lock()
				clear(c.items)
				c.lru.Init()
				c.Unlock()
				return
			}
		}
	}()
	return func() { close(stop); <-done }
}
