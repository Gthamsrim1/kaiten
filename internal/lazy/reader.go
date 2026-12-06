// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lazy

import (
	"context"
	"io"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/layer"
)

const (
	readWindow     = 1 << 20
	prefetchWindow = 4 << 20
	prefetchMin    = 1 << 20
	maxGap         = 64 << 10
)

type Reader struct {
	ctx    context.Context
	cancel context.CancelFunc
	st     *cas.Store
	files  map[string]*file
	blobs  []*blob
	sem    chan struct{}
	Total  int64
	Done   atomic.Int64
}

func New(ctx context.Context, st *cas.Store, entries []*layer.Entry) *Reader {
	r := &Reader{st: st, files: map[string]*file{}, sem: make(chan struct{}, 8)}
	r.ctx, r.cancel = context.WithCancel(ctx)
	byRef := map[string]*blob{}
	for _, e := range entries {
		if !e.IsRemote() || r.files[e.Remote.Digest] != nil {
			continue
		}
		b := byRef[e.Remote.Blob]
		if b == nil {
			b = &blob{ref: e.Remote.Blob}
			b.cond = sync.NewCond(&b.mu)
			byRef[e.Remote.Blob] = b
			r.blobs = append(r.blobs, b)
		}
		f := &file{b: b, digest: e.Remote.Digest, size: e.Size, parts: e.Remote.Parts, state: make([]uint8, len(e.Remote.Parts))}
		r.Total += f.compressed()
		r.files[f.digest] = f
		b.files = append(b.files, f)
	}
	if len(r.files) == 0 {
		return nil
	}
	for _, b := range r.blobs {
		b.index()
	}
	return r
}

func (r *Reader) Open(e *layer.Entry) {
	f := r.files[e.Remote.Digest]
	if f == nil {
		return
	}
	f.b.mu.Lock()
	err := f.openLocked(r.st)
	start := err == nil && f.cas == nil && f.size >= prefetchMin && !f.prefetching
	f.prefetching = f.prefetching || start
	f.b.mu.Unlock()
	if start {
		go r.prefetch(f)
	}
}

func (r *Reader) ReadAt(e *layer.Entry, dst []byte, off int64) (int, error) {
	f := r.files[e.Remote.Digest]
	if f == nil {
		return 0, io.ErrUnexpectedEOF
	}
	f.b.mu.Lock()
	err := f.openLocked(r.st)
	f.b.mu.Unlock()
	if err != nil {
		return 0, err
	}
	if f.cas != nil {
		return f.cas.readAt(r.st, dst, off)
	}
	end := min(off+int64(len(dst)), f.size)
	if off >= end {
		return 0, nil
	}
	for i := f.partAt(off); i < len(f.parts) && f.parts[i].At < end; i++ {
		if err := r.ensure(f, i, readWindow); err != nil {
			return 0, err
		}
	}
	n, err := f.fd.ReadAt(dst[:end-off], off)
	if err == io.EOF {
		err = nil
	}
	return n, err
}

func (r *Reader) Close() {
	r.cancel()
	for _, b := range r.blobs {
		b.mu.Lock()
		b.cond.Broadcast()
		b.mu.Unlock()
	}
}

func (r *Reader) prefetch(f *file) {
	for i := 0; i < len(f.parts) && r.ctx.Err() == nil; i++ {
		r.sem <- struct{}{}
		f.b.mu.Lock()
		if f.state[i] != stateMissing {
			f.b.mu.Unlock()
			<-r.sem
			continue
		}
		items := f.b.claim(r.st, f.first+i, prefetchWindow)
		f.b.mu.Unlock()
		if last := items[len(items)-1]; last.f == f {
			i = last.i
		}
		go func() {
			r.fetch(f.b, items)
			<-r.sem
		}()
	}
}

func (f *file) compressed() int64 {
	start, end := layer.Extent(f.parts)
	return end - start
}

func (f *file) partAt(off int64) int {
	return sort.Search(len(f.parts), func(i int) bool { return f.parts[i].At+f.parts[i].Size > off })
}
