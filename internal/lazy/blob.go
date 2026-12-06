// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lazy

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/registry"
)

const (
	stateUnknown uint8 = iota
	stateMissing
	stateInflight
	statePresent
)

type blob struct {
	ref   string
	mu    sync.Mutex
	cond  *sync.Cond
	files []*file
	items []item

	once   sync.Once
	ranges func(start, end int64) (io.ReadCloser, error)
	err    error
}

type item struct {
	f *file
	i int
}

func (it item) part() layer.Part { return it.f.parts[it.i] }

type file struct {
	b           *blob
	digest      string
	size        int64
	parts       []layer.Part
	first       int
	state       []uint8
	opened      bool
	prefetching bool
	fd          *os.File
	cas         *casFile
	err         error
}

func (b *blob) index() {
	sort.SliceStable(b.files, func(i, j int) bool { return b.files[i].parts[0].Offset < b.files[j].parts[0].Offset })
	for _, f := range b.files {
		f.first = len(b.items)
		for i := range f.parts {
			b.items = append(b.items, item{f, i})
		}
	}
}

func (b *blob) fetcher(ctx context.Context) (func(start, end int64) (io.ReadCloser, error), error) {
	b.once.Do(func() { b.ranges, b.err = registry.BlobRanges(ctx, b.ref) })
	return b.ranges, b.err
}

func (f *file) openLocked(st *cas.Store) error {
	if f.opened {
		return f.err
	}
	f.opened = true
	if refs, ok := st.File(f.digest); ok {
		if c := newCasFile(refs); c.size == f.size {
			f.cas = c
			f.mark(statePresent)
			return nil
		}
	}
	path := image.StagingPath(f.digest)
	os.MkdirAll(filepath.Dir(path), 0o755)
	initial := stateMissing
	fd, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		initial = stateUnknown
		fd, err = os.OpenFile(path, os.O_RDWR, 0)
	}
	if err == nil {
		if info, serr := fd.Stat(); serr == nil && info.Size() != f.size {
			err = fd.Truncate(f.size)
		}
	}
	if err != nil {
		f.err = err
		return err
	}
	f.fd = fd
	f.mark(initial)
	if initial == stateUnknown {
		f.markHoles()
	}
	return nil
}

func (f *file) mark(s uint8) {
	for i, p := range f.parts {
		if p.Zeros {
			f.state[i] = statePresent
		} else {
			f.state[i] = s
		}
	}
}

func (b *blob) claim(st *cas.Store, start int, max int64) []item {
	first := b.items[start]
	first.f.state[first.i] = stateInflight
	out := []item{first}
	end := first.part().End
	for j := start + 1; j < len(b.items); j++ {
		it := b.items[j]
		if it.f.openLocked(st) != nil {
			break
		}
		p := it.part()
		if p.Zeros && it.f.state[it.i] == statePresent {
			continue
		}
		if it.f.state[it.i] != stateMissing || p.Offset < end || p.Offset-end > maxGap || p.End-first.part().Offset > max {
			break
		}
		it.f.state[it.i] = stateInflight
		out = append(out, it)
		end = p.End
	}
	return out
}
