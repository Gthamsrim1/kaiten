// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"fmt"
	"io"

	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/klauspost/compress/zstd"
)

type partsReader struct {
	body  io.Reader
	pos   int64
	parts []layer.Part
	cur   io.Reader
	limit *io.LimitedReader
	dec   *zstd.Decoder
}

func (p *partsReader) Read(b []byte) (int, error) {
	for {
		if p.cur == nil {
			if len(p.parts) == 0 {
				return 0, io.EOF
			}
			part := p.parts[0]
			if part.Offset < p.pos {
				return 0, fmt.Errorf("overlapping ranges at %d", part.Offset)
			}
			if _, err := io.CopyN(io.Discard, p.body, part.Offset-p.pos); err != nil {
				return 0, err
			}
			p.pos = part.End
			p.limit = &io.LimitedReader{R: p.body, N: part.End - part.Offset}
			if part.Zeros {
				p.cur = io.LimitReader(zeros{}, part.Size)
			} else if err := p.dec.Reset(p.limit); err != nil {
				return 0, err
			} else {
				p.cur = p.dec
			}
		}
		n, err := p.cur.Read(b)
		if err == io.EOF {
			io.Copy(io.Discard, p.limit)
			p.cur, p.parts = nil, p.parts[1:]
			if n > 0 {
				return n, nil
			}
			continue
		}
		return n, err
	}
}

type zeros struct{}

func (zeros) Read(b []byte) (int, error) {
	clear(b)
	return len(b), nil
}
