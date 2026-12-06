// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package zstdchunked

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"hash"
	"hash/crc64"
	"io"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/klauspost/compress/zstd"
)

const rememberMin = 16 << 10

var (
	crcTable = crc64.MakeTable(crc64.ISO)
	tocTypes = map[byte]string{tar.TypeDir: "dir", tar.TypeReg: "reg", tar.TypeSymlink: "symlink",
		tar.TypeLink: "hardlink", tar.TypeChar: "char", tar.TypeBlock: "block", tar.TypeFifo: "fifo"}
)

type stream struct {
	out  *counter
	enc  *zstd.Encoder
	open bool
	diff hash.Hash
	meta bool
	seg  []byte
}

func (s *stream) Write(p []byte) (int, error) {
	s.diff.Write(p)
	if s.meta {
		s.seg = append(s.seg, p...)
	}
	if !s.open {
		s.enc.Reset(s.out)
		s.open = true
	}
	return s.enc.Write(p)
}

func (s *stream) cut() error {
	if !s.open {
		return nil
	}
	s.open = false
	return s.enc.Close()
}

func (s *stream) take() []byte {
	seg := s.seg
	s.seg = nil
	return seg
}

func (s *stream) content(tw *tar.Writer, e layer.Entry, st *cas.Store, t *layer.TOCEntry) ([]layer.TOCEntry, []byte, error) {
	if err := s.cut(); err != nil {
		return nil, nil, err
	}
	s.meta = false
	defer func() { s.meta = true }()
	file, crc := sha256.New(), crc64.New(crcTable)
	var chunks []layer.TOCEntry
	var at int64
	t.Offset = s.out.n
	for i, c := range e.Chunks {
		data, err := st.Get(c.Hash, c.Length)
		if err != nil {
			return nil, nil, err
		}
		start := s.out.n
		if _, err := tw.Write(data); err != nil {
			return nil, nil, err
		}
		if err := s.cut(); err != nil {
			return nil, nil, err
		}
		file.Write(data)
		crc.Write(data)
		digest := "sha256:" + hex.EncodeToString(c.Hash[:])
		if i == 0 {
			t.ChunkSize, t.ChunkDigest = int64(len(data)), digest
		} else {
			chunks = append(chunks, layer.TOCEntry{Type: "chunk", Name: t.Name, Offset: start, EndOffset: s.out.n,
				ChunkOffset: at, ChunkSize: int64(len(data)), ChunkDigest: digest})
		}
		at += int64(len(data))
	}
	t.EndOffset, t.Digest = s.out.n, "sha256:"+hex.EncodeToString(file.Sum(nil))
	if len(chunks) == 0 {
		t.ChunkSize, t.ChunkDigest = 0, ""
	}
	if t.Size >= rememberMin {
		st.RememberFile(t.Digest, e.Chunks)
	}
	return chunks, crc.Sum(nil), nil
}

func tocEntry(h *tar.Header) layer.TOCEntry {
	mtime := h.ModTime
	t := layer.TOCEntry{Type: tocTypes[h.Typeflag], Name: h.Name, LinkName: h.Linkname, Mode: h.Mode, Size: h.Size,
		UID: h.Uid, GID: h.Gid, ModTime: &mtime, DevMajor: h.Devmajor, DevMinor: h.Devminor}
	for k, v := range h.PAXRecords {
		if name, ok := strings.CutPrefix(k, "SCHILY.xattr."); ok {
			if t.Xattrs == nil {
				t.Xattrs = map[string]string{}
			}
			t.Xattrs[name] = base64.StdEncoding.EncodeToString([]byte(v))
		}
	}
	return t
}

type counter struct {
	w io.Writer
	n int64
}

func (c *counter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}
