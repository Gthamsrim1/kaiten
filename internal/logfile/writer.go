// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package logfile

import (
	"bytes"
	"io"
	"os"
	"strconv"
	"sync"
	"time"
)

const (
	DefaultMaxSize  = 20 << 20
	DefaultMaxFiles = 5
)

type Writer struct {
	mu    sync.Mutex
	path  string
	f     *os.File
	size  int64
	max   int64
	files int
}

func Open(path string, maxSize int64, maxFiles int) (*Writer, error) {
	if maxSize == 0 {
		maxSize = DefaultMaxSize
	}
	if maxFiles == 0 {
		maxFiles = DefaultMaxFiles
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o640)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	return &Writer{path: path, f: f, size: st.Size(), max: maxSize, files: maxFiles}, nil
}

func (w *Writer) Stream(name string) io.Writer { return &stream{w: w, name: name} }

func (w *Writer) Event(msg string) { w.Stream(Event).Write([]byte(msg + "\n")) }

func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.f.Close()
}

type stream struct {
	w    *Writer
	name string
}

func (s *stream) Write(p []byte) (int, error) {
	n := len(p)
	ts := time.Now().UTC().AppendFormat(make([]byte, 0, 40), time.RFC3339Nano)
	buf := make([]byte, 0, len(p)+(len(ts)+len(s.name)+5)*(bytes.Count(p, []byte{'\n'})+1))
	for len(p) > 0 {
		flag, line := byte('F'), p
		if i := bytes.IndexByte(p, '\n'); i >= 0 {
			line, p = p[:i], p[i+1:]
		} else {
			flag, p = 'P', nil
		}
		buf = append(buf, ts...)
		buf = append(buf, ' ')
		buf = append(buf, s.name...)
		buf = append(buf, ' ', flag, ' ')
		buf = append(buf, line...)
		buf = append(buf, '\n')
	}
	if err := s.w.write(buf); err != nil {
		return 0, err
	}
	return n, nil
}

func (w *Writer) write(b []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	for len(b) > 0 {
		part := b
		if room := w.max - w.size; int64(len(b)) > room {
			cut := bytes.LastIndexByte(b[:max(room, 0)], '\n') + 1
			if cut == 0 && w.size > 0 {
				if err := w.rotate(); err != nil {
					return err
				}
				continue
			}
			if cut == 0 {
				if cut = bytes.IndexByte(b, '\n') + 1; cut == 0 {
					cut = len(b)
				}
			}
			part = b[:cut]
		}
		n, err := w.f.Write(part)
		w.size += int64(n)
		if err != nil {
			return err
		}
		b = b[len(part):]
	}
	return nil
}

func (w *Writer) rotate() error {
	w.f.Close()
	if w.files > 1 {
		for i := w.files - 1; i >= 1; i-- {
			from := w.path
			if i > 1 {
				from = w.path + "." + strconv.Itoa(i-1)
			}
			os.Rename(from, w.path+"."+strconv.Itoa(i))
		}
	}
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return err
	}
	w.f, w.size = f, 0
	return nil
}
