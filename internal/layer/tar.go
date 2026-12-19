// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layer

import (
	"archive/tar"
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/chunk"
	"github.com/Gthamsrim1/kaiten/internal/store"
	"github.com/klauspost/compress/gzip"
	"github.com/klauspost/compress/zstd"
	"golang.org/x/sys/unix"
)

const (
	whiteoutPrefix = ".wh."
	opaqueMarker   = ".wh..wh..opq"
)

func Decompress(r *bufio.Reader) (io.ReadCloser, error) {
	magic, _ := r.Peek(4)
	switch {
	case bytes.HasPrefix(magic, []byte{0x1f, 0x8b}):
		gz, err := gzip.NewReader(r)
		if err != nil {
			return nil, err
		}
		return gz, nil
	case bytes.HasPrefix(magic, []byte{0x28, 0xb5, 0x2f, 0xfd}):
		zr, err := zstd.NewReader(r)
		if err != nil {
			return nil, err
		}
		return zr.IOReadCloser(), nil
	}
	return io.NopCloser(r), nil
}

func FromTar(r io.Reader, st *cas.Store, b *Budget) ([]Entry, error) {
	tr := tar.NewReader(r)
	content := b.Reader(tr)
	var entries []Entry

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return entries, st.Flush()
		}
		if err != nil {
			return nil, err
		}

		e, ok := fromHeader(hdr)
		if !ok {
			continue
		}

		size := int64(0)
		if e.Kind == Reg {
			size = hdr.Size
		}
		if err := b.addEntry(&e, size); err != nil {
			return nil, err
		}
		if e.Kind == Reg {
			if e.Chunks, e.Size, err = storeChunks(content, st); err != nil {
				return nil, fmt.Errorf("%s: %w", hdr.Name, err)
			}
		}
		entries = append(entries, e)
	}
}

func fromHeader(hdr *tar.Header) (Entry, bool) {
	p := Clean(hdr.Name)
	dir, base := path.Split(p)
	dir = strings.TrimSuffix(dir, "/")
	switch {
	case base == opaqueMarker:
		return Entry{Path: dir, Kind: Opaque}, true
	case strings.HasPrefix(base, whiteoutPrefix):
		name := strings.TrimPrefix(base, whiteoutPrefix)
		if name == "" || name == "." || name == ".." {
			return Entry{}, false
		}
		return Entry{Path: path.Join(dir, name), Kind: Whiteout}, true
	}

	e := Entry{
		Path:  p,
		Mode:  uint32(hdr.Mode) & 0o7777,
		UID:   uint32(hdr.Uid),
		GID:   uint32(hdr.Gid),
		Mtime: hdr.ModTime.Unix(),
		Rdev:  unix.Mkdev(uint32(hdr.Devmajor), uint32(hdr.Devminor)),
	}

	for k, v := range hdr.PAXRecords {
		if name, ok := strings.CutPrefix(k, "SCHILY.xattr."); ok {
			if e.Xattrs == nil {
				e.Xattrs = map[string][]byte{}
			}
			e.Xattrs[name] = []byte(v)
		}
	}

	switch hdr.Typeflag {
	case tar.TypeDir:
		e.Kind = Dir
	case tar.TypeReg:
		e.Kind = Reg
	case tar.TypeSymlink:
		e.Kind, e.Link = Symlink, hdr.Linkname
	case tar.TypeLink:
		e.Kind, e.Link = Hardlink, Clean(hdr.Linkname)
	case tar.TypeChar:
		e.Kind = Char
	case tar.TypeBlock:
		e.Kind = Block
	case tar.TypeFifo:
		e.Kind = Fifo
	default:
		return Entry{}, false
	}
	return e, true
}

func StoreChunks(r io.Reader, st *cas.Store) ([]store.ChunkRef, int64, error) {
	return storeChunks(r, st)
}

func storeChunks(r io.Reader, st *cas.Store) ([]store.ChunkRef, int64, error) {
	var refs []store.ChunkRef
	n, err := chunk.Stream(r, chunk.Default, func(c chunk.Chunk) error {
		refs = append(refs, store.ChunkRef{Hash: c.Hash, Length: c.Length})
		st.PutAsync(c.Hash, c.Data)
		return nil
	})
	return refs, n, err
}

func Clean(name string) string {
	p := path.Clean("/" + name)
	return strings.TrimPrefix(p, "/")
}
