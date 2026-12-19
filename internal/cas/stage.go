// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cas

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/unix"
)

type staged struct {
	tmp  string
	h    [32]byte
	size int64
}

func (s *Store) queued(h [32]byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.inQueue[h]; ok {
		return true
	}
	if s.inQueue == nil {
		s.inQueue = map[[32]byte]struct{}{}
	}
	s.inQueue[h] = struct{}{}
	return false
}

func (s *Store) stage(h [32]byte, data []byte) error {
	dir := filepath.Dir(s.path(h))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-")
	if err != nil {
		return err
	}
	enc := encode(data)
	counters.fresh.Add(1)
	counters.written.Add(int64(len(enc)))
	if _, err = tmp.Write(enc); err == nil {
		unix.SyncFileRange(int(tmp.Fd()), 0, 0, unix.SYNC_FILE_RANGE_WRITE)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp.Name())
		return err
	}
	s.mu.Lock()
	s.staged = append(s.staged, staged{tmp: tmp.Name(), h: h, size: int64(len(enc))})
	s.mu.Unlock()
	return nil
}

func (s *Store) Discard() {
	s.wg.Wait()
	s.publish(errors.New("discarded"))
}

func (s *Store) publish(failed error) error {
	s.publishing.Lock()
	defer s.publishing.Unlock()
	s.mu.Lock()
	list := s.staged
	s.staged, s.inQueue = nil, nil
	s.mu.Unlock()
	if len(list) == 0 {
		return failed
	}
	if failed == nil {
		failed = s.syncfs()
	}
	var next, total atomic.Int64
	var first atomic.Pointer[error]
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), 8, len(list)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := int(next.Add(1)) - 1; k < len(list); k = int(next.Add(1)) - 1 {
				c := list[k]
				if failed != nil {
					os.Remove(c.tmp)
				} else if added, err := place(c.tmp, s.path(c.h)); err != nil {
					os.Remove(c.tmp)
					first.CompareAndSwap(nil, &err)
				} else if added {
					total.Add(c.size)
				}
			}
		}()
	}
	wg.Wait()
	if n := total.Load(); n > 0 {
		s.addUsage(n)
	}
	if failed != nil {
		return failed
	}
	if err := first.Load(); err != nil {
		return *err
	}
	return nil
}

func place(tmp, final string) (bool, error) {
	err := unix.Renameat2(unix.AT_FDCWD, tmp, unix.AT_FDCWD, final, unix.RENAME_NOREPLACE)
	switch {
	case errors.Is(err, unix.EEXIST):
		return false, os.Remove(tmp)
	case errors.Is(err, unix.EINVAL), errors.Is(err, unix.ENOSYS):
		return true, os.Rename(tmp, final)
	}
	return err == nil, err
}

func (s *Store) syncfs() error {
	f, err := os.Open(s.dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return unix.Syncfs(int(f.Fd()))
}
