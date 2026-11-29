// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package chunk

import (
	"crypto/sha256"
	"errors"
	"io"
	"math/bits"
	"sync"
)

var streamBufs = sync.Pool{New: func() any { b := make([]byte, 4<<20); return &b }}

func Stream(r io.Reader, p Params, fn func(Chunk) error) (int64, error) {
	if err := p.Validate(); err != nil {
		return 0, err
	}

	bh := NewBuzhash(p.Window)
	mask := uint64(p.AvgSize - 1)
	bp := streamBufs.Get().(*[]byte)
	defer streamBufs.Put(bp)
	buf := *bp
	var start, pos, end int
	var offset int64
	eof := false

	emit := func(cut int) error {
		c := Chunk{Offset: offset, Length: uint32(cut - start), Hash: sha256.Sum256(buf[start:cut]), Data: buf[start:cut]}
		offset += int64(cut - start)
		start = cut
		return fn(c)
	}

	for {
		if pos == end {
			if eof {
				if start < end {
					if err := emit(end); err != nil {
						return offset, err
					}
				}
				return offset, nil
			}
			end = copy(buf, buf[start:end])
			pos, start = end, 0
			m, err := io.ReadFull(r, buf[end:])
			end += m
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				eof = true
			} else if err != nil {
				return offset, err
			}
			continue
		}

		for ; pos < end && !bh.Ready(); pos++ {
			bh.Roll(buf[pos])
		}

		h, wpos, win, size := bh.hash, bh.pos, bh.window, bh.size
		cut := -1
		for pos < end {
			b := buf[pos]
			h = bits.RotateLeft64(h, 1) ^ bh.out[win[wpos]] ^ bh.table[b]
			win[wpos] = b
			if wpos++; wpos == size {
				wpos = 0
			}
			pos++
			if n := pos - start; n >= p.MinSize && (n >= p.MaxSize || h&mask == 0) {
				cut = pos
				break
			}
		}
		bh.hash, bh.pos = h, wpos
		if cut >= 0 {
			if err := emit(cut); err != nil {
				return offset, err
			}
		}
	}
}
