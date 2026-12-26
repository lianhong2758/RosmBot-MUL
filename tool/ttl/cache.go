// Package ttl 提供并发安全的滑动过期缓存。
package ttl

import (
	"sync"
	"time"
)

type entry[V any] struct {
	value   V
	expires time.Time
}

type Cache[K comparable, V any] struct {
	mu       sync.Mutex
	lifetime time.Duration
	items    map[K]entry[V]
}

func NewCache[K comparable, V any](lifetime time.Duration) *Cache[K, V] {
	return &Cache[K, V]{lifetime: lifetime, items: make(map[K]entry[V])}
}

func (c *Cache[K, V]) Set(key K, value V) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.store(key, value)
}

// Get 命中时续期，未命中时返回零值。
func (c *Cache[K, V]) Get(key K) V {
	return c.GetOrCreate(key, nil)
}

// GetOrCreate 仅在缺失或过期时创建值。create 在锁内执行，不能重入缓存。
func (c *Cache[K, V]) GetOrCreate(key K, create func() V) V {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.items[key]
	if ok && time.Now().Before(e.expires) {
		c.store(key, e.value)
		return e.value
	}
	if create == nil {
		var zero V
		return zero
	}
	value := create()
	c.store(key, value)
	return value
}

func (c *Cache[K, V]) store(key K, value V) {
	// 仅从空缓存首次写入时启动清理，最后一项过期后自动停止。
	if len(c.items) == 0 {
		time.AfterFunc(time.Minute, c.sweep)
	}
	c.items[key] = entry[V]{value: value, expires: time.Now().Add(c.lifetime)}
}

func (c *Cache[K, V]) sweep() {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	for k, e := range c.items {
		if !now.Before(e.expires) {
			delete(c.items, k)
		}
	}
	if len(c.items) > 0 {
		time.AfterFunc(time.Minute, c.sweep)
	}
}
