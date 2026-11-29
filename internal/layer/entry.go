// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layer

import (
	"bytes"
	"encoding/gob"
	"os"
	"path/filepath"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/store"
)

type Kind uint8

const (
	Dir Kind = iota
	Reg
	Symlink
	Hardlink
	Char
	Block
	Fifo
	Whiteout
	Opaque
)

type Entry struct {
	Path   string
	Kind   Kind
	Mode   uint32
	UID    uint32
	GID    uint32
	Size   int64
	Mtime  int64
	Link   string
	Rdev   uint64
	Chunks []store.ChunkRef
	Xattrs map[string][]byte
}

func Save(path string, entries []Entry) error {
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(entries); err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, cas.Compress(buf.Bytes()), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func Load(path string) ([]Entry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	data, err := cas.Decompress(raw)
	if err != nil {
		return nil, err
	}

	var entries []Entry
	err = gob.NewDecoder(bytes.NewReader(data)).Decode(&entries)
	return entries, err
}

func Size(entries []Entry) int64 {
	var n int64
	for _, e := range entries {
		n += e.Size
	}
	return n
}
