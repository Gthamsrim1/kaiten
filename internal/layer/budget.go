// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layer

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"sync"

	"golang.org/x/sys/unix"
)

const (
	defaultMaxGB    = 64
	defaultMaxFiles = 1_000_000
	maxMeta         = 512 << 20
	spaceEvery      = 32 << 20
	spaceReserve    = 256 << 20
)

type Budget struct {
	mu                 sync.Mutex
	files, bytes, meta int64
	maxFiles, maxBytes int64
	free               func() (int64, error)
}

func NewBudget(dir string) (*Budget, error) {
	gb, err := setting("KAITEN_MAX_IMAGE_GB", defaultMaxGB)
	if err != nil {
		return nil, err
	}
	files, err := setting("KAITEN_MAX_IMAGE_FILES", defaultMaxFiles)
	if err != nil {
		return nil, err
	}
	return &Budget{maxFiles: files, maxBytes: gb * 1e9, free: func() (int64, error) {
		var s unix.Statfs_t
		err := unix.Statfs(dir, &s)
		return int64(s.Bavail) * s.Bsize, err
	}}, nil
}

func setting(name string, def int64) (int64, error) {
	v := os.Getenv(name)
	if v == "" {
		return def, nil
	}
	n, err := strconv.ParseInt(v, 10, 32)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s=%q: want a whole number above 0", name, v)
	}
	return n, nil
}

func (b *Budget) Add(files, bytes, meta int64) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch {
	case files < 0 || bytes < 0 || meta < 0:
		return fmt.Errorf("negative size in image")
	case files > b.maxFiles-b.files:
		return fmt.Errorf("image has more than %d files (set KAITEN_MAX_IMAGE_FILES to allow more)", b.maxFiles)
	case bytes > b.maxBytes-b.bytes:
		return fmt.Errorf("image unpacks to more than %d GB (set KAITEN_MAX_IMAGE_GB to allow more)", b.maxBytes/1e9)
	case meta > maxMeta-b.meta:
		return fmt.Errorf("image has more than %d MB of file names and attributes", maxMeta>>20)
	}
	b.files, b.bytes, b.meta = b.files+files, b.bytes+bytes, b.meta+meta
	return nil
}

func (b *Budget) Refund(files, bytes, meta int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.files, b.bytes, b.meta = b.files-files, b.bytes-bytes, b.meta-meta
}

func (b *Budget) AddEntries(entries []Entry) error {
	for i := range entries {
		if err := b.addEntry(&entries[i], entries[i].Size); err != nil {
			return err
		}
	}
	return nil
}

func (b *Budget) addEntry(e *Entry, size int64) error {
	meta := len(e.Path) + len(e.Link)
	for k, v := range e.Xattrs {
		meta += len(k) + len(v)
	}
	return b.Add(1, size, int64(meta))
}

func (b *Budget) Reader(r io.Reader) io.Reader { return &budgetReader{b: b, r: r} }

type budgetReader struct {
	b *Budget
	r io.Reader
	n int64

	full error
}

func (r *budgetReader) Read(p []byte) (int, error) {
	if r.full != nil {
		return 0, r.full
	}
	n, err := r.r.Read(p)
	if r.n += int64(n); r.n >= spaceEvery {
		r.n = 0
		if free, ferr := r.b.free(); ferr == nil && free < spaceReserve {
			r.full = fmt.Errorf("the disk is almost full (%d MB left): `kaiten system prune` removes what is already unpacked", free>>20)
			return n, r.full
		}
	}
	return n, err
}
