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
	return VerifyTarSplit(split, diffID, func(name string, w io.Writer) (int64, error) {
		var n int64
		for _, r := range files[name] {
			data, err := st.Get(r.Hash, r.Length)
			if err != nil {
				return n, err
			}
			w.Write(data)
			n += int64(len(data))
		}
		return n, nil
	})
}

func VerifyTarSplit(split []byte, diffID string, content func(name string, w io.Writer) (int64, error)) error {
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
			n, err := content(layer.Clean(name), h)
			if err != nil {
				return err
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

func (c *Client) fetchSpan(d Descriptor, span []chunkedFile, st *cas.Store, budget *layer.Budget) (map[string][]store.ChunkRef, int64, error) {
	start, end := span[0].start, span[len(span)-1].end
	body := io.NopCloser(bytes.NewReader(nil))
	if end > start {
		var err error
		if body, err = c.blobRange(d.Digest, start, end); err != nil {
			return nil, 0, err
		}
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
		refs, n, err := layer.StoreChunks(budget.Reader(io.TeeReader(r, h)), st)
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
