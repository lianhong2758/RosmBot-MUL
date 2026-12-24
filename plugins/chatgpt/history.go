package chatgpt

import (
	"container/list"
	"crypto/sha256"
	"strings"
	"sync"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

const (
	maxTurns        = 12
	maxSessions     = 512
	maxSessionBytes = 64 << 10
	historyTTL      = 15 * time.Minute
)

type turnPair struct{ question, answer string }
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

func (c *historyStore) save(key rosm.SessionKey, id historyID, old []turnPair, q, a string) {
	left := maxSessionBytes - len(q) - len(a)
	if left < 0 {
		c.reset(key)
		return
	}
	start := len(old)
	for start > 0 && len(old)-start < maxTurns-1 {
		t := old[start-1]
		left -= len(t.question) + len(t.answer)
		if left < 0 {
			break
		}
		start--
	}
	turns := make([]turnPair, len(old)-start+1)
	copy(turns, old[start:])
	turns[len(turns)-1] = turnPair{strings.Clone(q), strings.Clone(a)}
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
