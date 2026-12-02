// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rofs

import (
	"runtime"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/Gthamsrim1/kaiten/internal/layer"
)

const (
	fillMin     = 8 << 20
	fillMax     = 512 << 20
	fillSegment = 1 << 20
	fillLead    = 2
)

type filler struct {
	mu     sync.Mutex
	taken  []bool
	next   int
	failed atomic.Bool
}

type fillJob struct {
	n   *node
	f   *filler
	off int64
}

var (
	fillOnce sync.Once
	fillJobs chan fillJob
	fillBufs = sync.Pool{New: func() any { b := make([]byte, fillSegment); return &b }}
)

func (n *node) startFill() {
	if n.e.Kind != layer.Reg || n.e.Size < fillMin || n.e.Size > fillMax || n.fill.Load() != nil {
		return
	}
	f := &filler{taken: make([]bool, (n.e.Size+fillSegment-1)/fillSegment)}
	if !n.fill.CompareAndSwap(nil, f) {
		return
	}
	fillOnce.Do(func() {
		fillJobs = make(chan fillJob)
		for range min(runtime.GOMAXPROCS(0), 8) {
			go fillWorker()
		}
	})
	go func() {
		for {
			seg, ok := f.take()
			if !ok || f.failed.Load() {
				return
			}
			fillJobs <- fillJob{n, f, int64(seg) * fillSegment}
		}
	}()
}

func (f *filler) take() (int, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.taken {
		s := (f.next + i) % len(f.taken)
		if !f.taken[s] {
			f.taken[s], f.next = true, s+1
			return s, true
		}
	}
	return 0, false
}

func (f *filler) readerAt(off int64) {
	f.mu.Lock()
	f.next = int(off/fillSegment+fillLead) % len(f.taken)
	f.mu.Unlock()
}

func fillWorker() {
	for j := range fillJobs {
		if j.f.failed.Load() {
			continue
		}
		bp := fillBufs.Get().(*[]byte)
		if !j.n.fillAt(j.off, *bp) {
			j.f.failed.Store(true)
		}
		fillBufs.Put(bp)
	}
}

func (n *node) fillAt(off int64, buf []byte) bool {
	dst := buf[:min(fillSegment, n.e.Size-off)]
	i := sort.Search(len(n.offs), func(i int) bool { return n.offs[i] > off }) - 1
	got := 0
	for ; i < len(n.e.Chunks) && got < len(dst); i++ {
		c := n.e.Chunks[i]
		m, err := n.st.ReadAtUncached(c.Hash, c.Length, off+int64(got)-n.offs[i], dst[got:])
		if err != nil {
			return false
		}
		got += m
	}
	return n.WriteCache(off, dst[:got]) == 0
}
