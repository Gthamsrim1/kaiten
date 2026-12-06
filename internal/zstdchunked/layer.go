// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package zstdchunked

import (
	"archive/tar"
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"unicode/utf8"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/klauspost/compress/zstd"
)

const (
	MediaType      = "application/vnd.oci.image.layer.v1.tar+zstd"
	TOCPosition    = "io.github.containers.zstd-chunked.manifest-position"
	TOCChecksum    = "io.github.containers.zstd-chunked.manifest-checksum"
	SplitPosition  = "io.github.containers.zstd-chunked.tarsplit-position"
	SplitChecksum  = "io.github.containers.zstd-chunked.tarsplit-checksum"
	skippableMagic = 0x184D2A50
	footerMagic    = "GNUlInUx"
)

type splitEntry struct {
	Type     int    `json:"type"`
	Name     string `json:"name,omitempty"`
	NameRaw  []byte `json:"name_raw,omitempty"`
	Size     int64  `json:"size,omitempty"`
	Payload  []byte `json:"payload"`
	Position int    `json:"position"`
}

func Layer(digest string, st *cas.Store) (*image.Tarball, error) {
	if image.IsPartial(digest) && image.FinishLayer != nil {
		if err := image.FinishLayer(digest); err != nil {
			return nil, err
		}
	}
	entries, err := layer.Load(image.LayerPath(digest))
	if err != nil {
		return nil, err
	}
	os.MkdirAll(home.Path("tmp"), 0o755)
	f, err := os.CreateTemp(home.Path("tmp"), "layer-")
	if err != nil {
		return nil, err
	}
	t := &image.Tarball{File: f, MediaType: MediaType}
	h := sha256.New()
	bw := bufio.NewWriterSize(io.MultiWriter(f, h), 1<<20)
	t.DiffID, t.Annotations, t.Size, err = Write(bw, entries, st)
	if err == nil {
		err = bw.Flush()
	}
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		t.Close()
		return nil, err
	}
	t.Digest = "sha256:" + hex.EncodeToString(h.Sum(nil))
	return t, nil
}

func Write(w io.Writer, entries []layer.Entry, st *cas.Store) (string, map[string]string, int64, error) {
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
	if err != nil {
		return "", nil, 0, err
	}
	defer enc.Close()
	s := &stream{out: &counter{w: w}, enc: enc, diff: sha256.New(), meta: true}
	tw := tar.NewWriter(s)
	var toc []layer.TOCEntry
	var split []byte
	pos := 0
	add := func(e splitEntry) {
		e.Position, pos = pos, pos+1
		line, _ := json.Marshal(e)
		split = append(append(split, line...), '\n')
	}
	for _, e := range entries {
		hdr, ok := layer.TarHeader(e)
		if !ok {
			continue
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return "", nil, 0, err
		}
		add(splitEntry{Type: 2, Payload: s.take()})
		t := tocEntry(hdr)
		file := splitEntry{Type: 1, Name: hdr.Name, Size: hdr.Size}
		if !utf8.ValidString(hdr.Name) {
			file.Name, file.NameRaw = "", []byte(hdr.Name)
		}
		var chunks []layer.TOCEntry
		if hdr.Typeflag == tar.TypeReg && hdr.Size > 0 {
			if chunks, file.Payload, err = s.content(tw, e, st, &t); err != nil {
				return "", nil, 0, err
			}
		}
		toc = append(append(toc, t), chunks...)
		add(file)
	}
	if err := tw.Close(); err != nil {
		return "", nil, 0, err
	}
	add(splitEntry{Type: 2, Payload: s.take()})
	if err := s.cut(); err != nil {
		return "", nil, 0, err
	}
	diffID := "sha256:" + hex.EncodeToString(s.diff.Sum(nil))
	ann, err := trailer(s.out, toc, split)
	return diffID, ann, s.out.n, err
}
