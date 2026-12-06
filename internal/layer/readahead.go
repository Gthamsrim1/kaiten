// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layer

import (
	"errors"
	"io"
)

const (
	aheadBlock = 512 << 10
	aheadDepth = 8
)

type ahead struct {
	full, free chan []byte
	cur, last  []byte
	err        error
	errc       chan error
	stop, done chan struct{}
}

func ReadAhead(r io.Reader) io.ReadCloser {
	a := &ahead{full: make(chan []byte, aheadDepth), free: make(chan []byte, aheadDepth+2),
		errc: make(chan error, 1), stop: make(chan struct{}), done: make(chan struct{})}
	for range aheadDepth + 2 {
		a.free <- make([]byte, aheadBlock)
	}
	go a.fill(r)
	return a
}

func (a *ahead) fill(r io.Reader) {
	err := io.ErrClosedPipe
	defer func() {
		a.errc <- err
		close(a.full)
		close(a.done)
	}()
	for {
		var buf []byte
		select {
		case buf = <-a.free:
		case <-a.stop:
			return
		}
		n, rerr := io.ReadFull(r, buf)
		if n > 0 {
			select {
			case a.full <- buf[:n]:
			case <-a.stop:
				return
			}
		}
		if rerr != nil {
			if err = rerr; errors.Is(rerr, io.ErrUnexpectedEOF) {
				err = io.EOF
			}
			return
		}
	}
}

func (a *ahead) Read(p []byte) (int, error) {
	for len(a.cur) == 0 {
		if a.err != nil {
			return 0, a.err
		}
		if a.last != nil {
			a.free <- a.last[:cap(a.last)]
			a.last = nil
		}
		b, ok := <-a.full
		if !ok {
			a.err = <-a.errc
			return 0, a.err
		}
		a.cur, a.last = b, b
	}
	n := copy(p, a.cur)
	a.cur = a.cur[n:]
	return n, nil
}

func (a *ahead) Close() error {
	select {
	case <-a.stop:
	default:
		close(a.stop)
	}
	for range a.full {
	}
	<-a.done
	a.cur, a.err = nil, io.ErrClosedPipe
	return nil
}
