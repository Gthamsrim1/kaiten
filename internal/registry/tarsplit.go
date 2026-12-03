// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/store"
	"github.com/klauspost/compress/zstd"
)

type splitEntry struct {
	Type    int    `json:"type"`
	Name    string `json:"name,omitempty"`
	NameRaw []byte `json:"name_raw,omitempty"`
	Size    int64  `json:"size,omitempty"`
	Payload []byte `json:"payload,omitempty"`
}

func replayTarSplit(split []byte, files map[string][]store.ChunkRef, st *cas.Store, diffID string) error {
	h := sha256.New()
	sc := bufio.NewScanner(bytes.NewReader(split))
	sc.Buffer(nil, 64<<20)
	for sc.Scan() {
		var e splitEntry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return fmt.Errorf("tar-split: %w", err)
		}
		switch e.Type {
		case 2:
			h.Write(e.Payload)
		case 1:
			name := e.Name
			if name == "" {
				name = string(e.NameRaw)
			}
			if e.Size == 0 {
				continue
			}
			var n int64
			for _, r := range files[layer.Clean(name)] {
				data, err := st.Get(r.Hash, r.Length)
				if err != nil {
					return err
				}
				h.Write(data)
				n += int64(len(data))
			}
			if n != e.Size {
				return fmt.Errorf("tar-split: %s has %d bytes, the table of contents %d", name, e.Size, n)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if got := "sha256:" + hex.EncodeToString(h.Sum(nil)); got != diffID {
		return fmt.Errorf("layer content %s does not match the image's diff id %s", got, diffID)
	}
	return nil
}

func (c *Client) fetchSpan(d Descriptor, span []chunkedFile, st *cas.Store) (map[string][]store.ChunkRef, int64, error) {
	start, end := span[0].parts[0].Offset, span[len(span)-1].parts[len(span[len(span)-1].parts)-1].EndOffset
	body, err := c.blobRange(d.Digest, start, end)
	if err != nil {
		return nil, 0, err
	}
	defer body.Close()
	dec, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1))
	if err != nil {
		return nil, 0, err
	}
	defer dec.Close()
	r := &partsReader{body: bufio.NewReaderSize(body, 1<<20), pos: start, dec: dec}
	out := map[string][]store.ChunkRef{}
	for _, f := range span {
		r.parts = f.parts
		h := sha256.New()
		refs, n, err := layer.StoreChunks(io.TeeReader(r, h), st)
		if err != nil {
			return nil, r.pos - start, fmt.Errorf("%s: %w", f.name, err)
		}
		if got := "sha256:" + hex.EncodeToString(h.Sum(nil)); n != f.size || got != f.digest {
			return nil, r.pos - start, fmt.Errorf("%s: content does not match the table of contents", f.name)
		}
		st.RememberFile(f.digest, refs)
		out[f.name] = refs
	}
	return out, end - start, nil
}

type partsReader struct {
	body  io.Reader
	pos   int64
	parts []layer.TOCEntry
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
			if part.Offset < p.pos || part.EndOffset < part.Offset {
				return 0, fmt.Errorf("overlapping ranges at %d", part.Offset)
			}
			if _, err := io.CopyN(io.Discard, p.body, part.Offset-p.pos); err != nil {
				return 0, err
			}
			p.pos = part.Offset
			p.limit = &io.LimitedReader{R: p.body, N: part.EndOffset - part.Offset}
			if part.ChunkType == "zeros" {
				p.cur = io.LimitReader(zeros{}, part.ChunkSize)
			} else if err := p.dec.Reset(p.limit); err != nil {
				return 0, err
			} else {
				p.cur = p.dec
			}
		}
		n, err := p.cur.Read(b)
		if err == io.EOF {
			io.Copy(io.Discard, p.limit)
			p.pos, p.cur, p.parts = p.parts[0].EndOffset, nil, p.parts[1:]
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
