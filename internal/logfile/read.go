// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package logfile

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"time"
)

type Options struct {
	Tail   int
	Since  time.Time
	Until  time.Time
	Events bool
	Follow bool
	Done   func() bool
}

func Read(path string, o Options, out func(Entry) error) error {
	files := Files(path)
	start, offset := 0, int64(0)
	if o.Tail >= 0 {
		start, offset = tailStart(files, o)
	}
	for i := start; i < len(files); i++ {
		f, err := os.Open(files[i])
		if err != nil {
			continue
		}
		if i == start {
			f.Seek(offset, io.SeekStart)
		}
		if i == len(files)-1 && o.Follow {
			return follow(path, f, o, out)
		}
		err = emit(bufio.NewReaderSize(f, 64<<10), o, out, false)
		f.Close()
		if err != nil {
			return err
		}
	}
	if o.Follow {
		f, err := waitFor(path, o)
		if f == nil {
			return err
		}
		return follow(path, f, o, out)
	}
	return nil
}

func emit(r *bufio.Reader, o Options, out func(Entry) error, keepPartial bool) error {
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 && (err == nil || !keepPartial) {
			if e := Parse(line); wanted(e, o) {
				if err := out(e); err != nil {
					return err
				}
			}
		}
		if err != nil {
			if keepPartial && len(line) > 0 {
				return errPartial(line)
			}
			return nil
		}
	}
}

type errPartial []byte

func (e errPartial) Error() string { return "partial line" }

func wanted(e Entry, o Options) bool {
	if e.Stream == Event && !o.Events {
		return false
	}
	if !o.Since.IsZero() && !e.Time.IsZero() && e.Time.Before(o.Since) {
		return false
	}
	return o.Until.IsZero() || e.Time.IsZero() || !e.Time.After(o.Until)
}

func tailStart(files []string, o Options) (int, int64) {
	need := o.Tail
	for i := len(files) - 1; i >= 0; i-- {
		f, err := os.Open(files[i])
		if err != nil {
			continue
		}
		off, found := scanBack(f, need, o)
		f.Close()
		if found >= need {
			return i, off
		}
		need -= found
	}
	return 0, 0
}

func scanBack(f *os.File, need int, o Options) (int64, int) {
	st, err := f.Stat()
	if err != nil || need == 0 {
		if err == nil {
			return st.Size(), 0
		}
		return 0, 0
	}
	end := st.Size()
	pos, found := end, 0
	var carry []byte
	buf := make([]byte, 64<<10)
	for pos > 0 {
		n := int64(len(buf))
		if pos < n {
			n = pos
		}
		pos -= n
		f.ReadAt(buf[:n], pos)
		chunk := append(append([]byte(nil), buf[:n]...), carry...)
		for {
			i := bytes.LastIndexByte(chunk[:max(len(chunk)-1, 0)], '\n')
			if i < 0 {
				break
			}
			if wanted(Parse(chunk[i+1:]), o) {
				found++
				if found == need {
					return pos + int64(i) + 1, found
				}
			}
			chunk = chunk[:i+1]
		}
		carry = chunk
	}
	if len(carry) > 0 && wanted(Parse(carry), o) {
		found++
	}
	return 0, found
}
