// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package logfile

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func follow(path string, f *os.File, o Options, out func(Entry) error) error {
	defer func() { f.Close() }()
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err == nil {
		defer unix.Close(fd)
		_, err = unix.InotifyAddWatch(fd, filepath.Dir(path), unix.IN_MODIFY|unix.IN_CREATE|unix.IN_MOVED_TO|unix.IN_CLOSE_WRITE)
	}
	if err != nil {
		fd = -1
	}
	var pending []byte
	r := bufio.NewReaderSize(f, 64<<10)
	for {
		done := o.Done != nil && o.Done()
		if err := drain(r, &pending, o, out); err != nil {
			return err
		}
		if next, ok := rotated(path, f); ok {
			if err := drain(r, &pending, o, out); err != nil {
				return err
			}
			if len(pending) > 0 {
				if e := Parse(pending); wanted(e, o) {
					out(e)
				}
				pending = nil
			}
			f.Close()
			f, r = next, bufio.NewReaderSize(next, 64<<10)
			continue
		}
		if done {
			if len(pending) > 0 {
				if e := Parse(pending); wanted(e, o) {
					return out(e)
				}
			}
			return nil
		}
		wait(fd)
	}
}

func drain(r *bufio.Reader, pending *[]byte, o Options, out func(Entry) error) error {
	if len(*pending) > 0 {
		line, err := r.ReadBytes('\n')
		*pending = append(*pending, line...)
		if err != nil {
			return nil
		}
		e := Parse(*pending)
		*pending = nil
		if wanted(e, o) {
			if err := out(e); err != nil {
				return err
			}
		}
	}
	err := emit(r, o, out, true)
	var p errPartial
	if errors.As(err, &p) {
		*pending = append((*pending)[:0], p...)
		return nil
	}
	return err
}

func rotated(path string, f *os.File) (*os.File, bool) {
	cur, err1 := f.Stat()
	now, err2 := os.Stat(path)
	if err1 != nil || err2 != nil || os.SameFile(cur, now) {
		return nil, false
	}
	next, err := os.Open(path)
	return next, err == nil
}

func waitFor(path string, o Options) (*os.File, error) {
	for {
		if f, err := os.Open(path); err == nil {
			return f, nil
		}
		if o.Done != nil && o.Done() {
			return nil, nil
		}
		wait(-1)
	}
}

func wait(fd int) {
	if fd < 0 {
		unix.Nanosleep(&unix.Timespec{Nsec: 100e6}, nil)
		return
	}
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	if n, _ := unix.Poll(fds, 100); n > 0 {
		buf := make([]byte, 4096)
		for {
			if _, err := unix.Read(fd, buf); err != nil {
				break
			}
		}
	}
}
