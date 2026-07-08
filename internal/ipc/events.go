package ipc

import (
	"context"
	"sync"
	"time"
)

// KeyedCoalescer batches events per key so concurrent emitters (e.g. multiple
// views) never clobber each other: within each tick the last value per key
// wins, and every dirty key is emitted.
type KeyedCoalescer[T any] struct {
	mu     sync.Mutex
	values map[string]T
	ticker *time.Ticker
	emit   func(T)
	ctx    context.Context
	cancel context.CancelFunc
}

func NewKeyedCoalescer[T any](interval time.Duration, emit func(T)) *KeyedCoalescer[T] {
	ctx, cancel := context.WithCancel(context.Background())
	c := &KeyedCoalescer[T]{
		values: make(map[string]T),
		ticker: time.NewTicker(interval),
		emit:   emit,
		ctx:    ctx,
		cancel: cancel,
	}
	go c.loop()
	return c
}

func (c *KeyedCoalescer[T]) Set(key string, value T) {
	c.mu.Lock()
	c.values[key] = value
	c.mu.Unlock()
}

// Drop discards any pending value for key (e.g. after a view is disposed).
func (c *KeyedCoalescer[T]) Drop(key string) {
	c.mu.Lock()
	delete(c.values, key)
	c.mu.Unlock()
}

func (c *KeyedCoalescer[T]) loop() {
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-c.ticker.C:
			c.Flush()
		}
	}
}

func (c *KeyedCoalescer[T]) Flush() {
	c.mu.Lock()
	if len(c.values) == 0 {
		c.mu.Unlock()
		return
	}
	pending := c.values
	c.values = make(map[string]T)
	c.mu.Unlock()

	for _, v := range pending {
		c.emit(v)
	}
}

func (c *KeyedCoalescer[T]) Close() {
	c.ticker.Stop()
	c.cancel()
	c.Flush()
}
