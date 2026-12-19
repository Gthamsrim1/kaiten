// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cas

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"
)

type Store struct {
	dir   string
	cache *lru

	mu       sync.Mutex
	inflight map[[32]byte]*call
	loads    atomic.Uint64

	writers sync.Once
	queue   chan pending
	wg      pendingWrites
	werr    atomic.Pointer[error]

	inQueue    map[[32]byte]struct{}
	staged     []staged
	publishing sync.Mutex
}

type pending struct {
	h    [32]byte
	data *[]byte
}

var writeBufs = sync.Pool{New: func() any { b := make([]byte, 0, 256<<10); return &b }}

type call struct {
	done chan struct{}
	err  error
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}

	return &Store{dir: dir, cache: newLRU(4 << 20), inflight: map[[32]byte]*call{}}, nil
}

func (s *Store) Dir() string { return s.dir }

func (s *Store) path(h [32]byte) string {
	name := hex.EncodeToString(h[:])
	return filepath.Join(s.dir, name[:2], name[2:])
}

func (s *Store) Has(h [32]byte) bool {
	_, err := os.Lstat(s.path(h))
	return err == nil
}

func (s *Store) Put(data []byte) ([32]byte, error) {
	h := sha256.Sum256(data)
	return h, s.PutHashed(h, data)
}

var counters struct{ written, fresh, reused, reusedBytes atomic.Int64 }

type Stats struct {
	Written     int64
	Fresh       int64
	Reused      int64
	ReusedBytes int64
}

func Counters() Stats {
	return Stats{counters.written.Load(), counters.fresh.Load(), counters.reused.Load(), counters.reusedBytes.Load()}
}

func (a Stats) Since(b Stats) Stats {
	return Stats{a.Written - b.Written, a.Fresh - b.Fresh, a.Reused - b.Reused, a.ReusedBytes - b.ReusedBytes}
}

func (s *Store) PutHashed(h [32]byte, data []byte) error {
	if s.Has(h) {
		counters.reused.Add(1)
		counters.reusedBytes.Add(int64(len(data)))
		return nil
	}

	p := s.path(h)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(p), ".tmp-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())

	enc := encode(data)
	counters.fresh.Add(1)
	counters.written.Add(int64(len(enc)))
	if _, err := tmp.Write(enc); err != nil {
		tmp.Close()
		return err
	}
	if err := unix.Fdatasync(int(tmp.Fd())); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	added, err := place(tmp.Name(), p)
	if added {
		s.addUsage(int64(len(enc)))
	}
	return err
}

func (s *Store) ReadAt(h [32]byte, size uint32, off int64, dst []byte) (int, error) {
	b, err := s.acquire(h, size)
	if err != nil {
		return 0, err
	}
	defer b.release()
	if off >= int64(len(b.data)) {
		return 0, nil
	}
	return copy(dst, b.data[off:]), nil
}

func (s *Store) ReadAtUncached(h [32]byte, size uint32, off int64, dst []byte) (int, error) {
	b, ok := s.cache.get(h)
	if !ok {
		var err error
		if b, err = s.load(h, size); err != nil {
			return 0, err
		}
	}
	defer b.release()
	if off >= int64(len(b.data)) {
		return 0, nil
	}
	return copy(dst, b.data[off:]), nil
}

func (s *Store) Get(h [32]byte, size uint32) ([]byte, error) {
	b, err := s.acquire(h, size)
	if err != nil {
		return nil, err
	}
	defer b.release()
	return append([]byte(nil), b.data...), nil
}

func (s *Store) Prefetch(h [32]byte, size uint32) {
	if s.cache.has(h) {
		return
	}
	select {
	case prefetchSlots <- struct{}{}:
		go func() {
			defer func() { <-prefetchSlots }()
			if b, err := s.acquire(h, size); err == nil {
				b.release()
			}
		}()
	default:
	}
}

var prefetchSlots = make(chan struct{}, 16)

func (s *Store) acquire(h [32]byte, size uint32) (*chunkBuf, error) {
	for {
		if b, ok := s.cache.get(h); ok {
			return b, nil
		}
		s.mu.Lock()
		if c, ok := s.inflight[h]; ok {
			s.mu.Unlock()
			<-c.done
			if c.err != nil {
				return nil, c.err
			}
			continue
		}
		if b, ok := s.cache.get(h); ok {
			s.mu.Unlock()
			return b, nil
		}
		c := &call{done: make(chan struct{})}
		s.inflight[h] = c
		s.mu.Unlock()

		b, err := s.load(h, size)
		if err == nil {
			s.cache.put(h, b)
		}
		c.err = err
		s.mu.Lock()
		delete(s.inflight, h)
		s.mu.Unlock()
		close(c.done)
		return b, err
	}
}

var rawBufs = sync.Pool{New: func() any { b := make([]byte, 0, 256<<10); return &b }}

func (s *Store) load(h [32]byte, size uint32) (*chunkBuf, error) {
	f, err := os.Open(s.path(h))
	if err != nil {
		return nil, fmt.Errorf("chunk %x: %w", h[:6], err)
	}
	defer f.Close()

	bp := rawBufs.Get().(*[]byte)
	defer rawBufs.Put(bp)
	raw := (*bp)[:0]
	for {
		if len(raw) == cap(raw) {
			raw = append(raw, 0)[:len(raw)]
		}
		n, err := f.Read(raw[len(raw):cap(raw)])
		raw = raw[:len(raw)+n]
		if err == io.EOF || (err == nil && n == 0) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("chunk %x: %w", h[:6], err)
		}
	}
	*bp = raw

	s.loads.Add(1)
	b := newBuf(int(size))
	if b.data, err = decodeInto(raw, b.data); err != nil {
		b.release()
		return nil, fmt.Errorf("chunk %x: %w: %v", h[:6], ErrCorrupt, err)
	}
	if len(b.data) != int(size) {
		b.release()
		return nil, fmt.Errorf("chunk %x: %w: %d bytes, want %d", h[:6], ErrCorrupt, len(b.data), size)
	}
	return b, nil
}

func (s *Store) TrimWhenIdle(every time.Duration, release func()) {
	last := s.loads.Load()
	trimmed := false
	for range time.Tick(every) {
		now := s.loads.Load()
		switch {
		case now != last:
			trimmed = false
		case !trimmed:
			s.cache.clear()
			release()
			trimmed = true
		}
		last = now
	}
}

func (s *Store) PutAsync(h [32]byte, data []byte) {
	if s.Has(h) || s.queued(h) {
		counters.reused.Add(1)
		counters.reusedBytes.Add(int64(len(data)))
		return
	}
	s.writers.Do(func() {
		s.queue = make(chan pending, 32)
		for range min(runtime.GOMAXPROCS(0), 8) {
			go func() {
				for p := range s.queue {
					if err := s.stage(p.h, *p.data); err != nil {
						s.werr.CompareAndSwap(nil, &err)
					}
					writeBufs.Put(p.data)
					s.wg.Done()
				}
			}()
		}
	})
	bp := writeBufs.Get().(*[]byte)
	*bp = append((*bp)[:0], data...)
	s.wg.Add(1)
	s.queue <- pending{h: h, data: bp}
}

func (s *Store) Flush() error {
	s.wg.Wait()
	var failed error
	if err := s.werr.Load(); err != nil {
		failed = *err
	}
	return s.publish(failed)
}

func (s *Store) Sync() error {
	if err := s.Flush(); err != nil {
		return err
	}
	return s.syncfs()
}

func (s *Store) Walk(fn func(h [32]byte, size int64) error) error {
	return filepath.WalkDir(s.dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := hex.DecodeString(filepath.Base(filepath.Dir(p)) + d.Name())
		if err != nil || len(b) != 32 {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return fn([32]byte(b), info.Size())
	})
}

func (s *Store) Remove(h [32]byte) error {
	info, statErr := os.Stat(s.path(h))
	err := os.Remove(s.path(h))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err == nil && statErr == nil {
		s.addUsage(-info.Size())
	}
	return err
}
