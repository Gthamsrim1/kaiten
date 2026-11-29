// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cas

import (
	"container/list"
	"sync"
	"sync/atomic"
)

type chunkBuf struct {
	data []byte
	refs atomic.Int32
}

var (
	classes = []int{32 << 10, 64 << 10, 128 << 10, 256 << 10}
	pools   = make([]sync.Pool, len(classes))
)

func classOf(size int) int {
	for i, c := range classes {
		if size <= c {
			return i
		}
	}
	return -1
}

func newBuf(size int) *chunkBuf {
	i := classOf(size)
	if i < 0 {
		b := &chunkBuf{data: make([]byte, 0, size)}
		b.refs.Store(1)
		return b
	}
	b, _ := pools[i].Get().(*chunkBuf)
	if b == nil {
		b = &chunkBuf{data: make([]byte, 0, classes[i])}
	}
	b.data = b.data[:0]
	b.refs.Store(1)
	return b
}

func (b *chunkBuf) release() {
	if b.refs.Add(-1) == 0 {
		if i := classOf(cap(b.data)); i >= 0 && classes[i] == cap(b.data) {
			pools[i].Put(b)
		}
	}
}

type lru struct {
	mu    sync.Mutex
	limit int
	size  int
	order *list.List
	items map[[32]byte]*list.Element
}

type lruItem struct {
	key [32]byte
	buf *chunkBuf
}

func newLRU(limit int) *lru {
	return &lru{limit: limit, order: list.New(), items: map[[32]byte]*list.Element{}}
}

func (c *lru) get(k [32]byte) (*chunkBuf, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if e, ok := c.items[k]; ok {
		c.order.MoveToFront(e)
		b := e.Value.(*lruItem).buf
		b.refs.Add(1)
		return b, true
	}
	return nil, false
}

func (c *lru) has(k [32]byte) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.items[k]
	return ok
}

func (c *lru) put(k [32]byte, b *chunkBuf) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, ok := c.items[k]; ok {
		return
	}
	b.refs.Add(1)
	c.items[k] = c.order.PushFront(&lruItem{key: k, buf: b})
	c.size += cap(b.data)

	for c.size > c.limit && c.order.Len() > 0 {
		e := c.order.Back()
		it := e.Value.(*lruItem)
		c.order.Remove(e)
		delete(c.items, it.key)
		c.size -= cap(it.buf.data)
		it.buf.release()
	}
}

func (c *lru) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range c.items {
		e.Value.(*lruItem).buf.release()
	}
	c.items, c.size = map[[32]byte]*list.Element{}, 0
	c.order.Init()
}
