// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layer

import (
	"archive/tar"
	"path"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"golang.org/x/sys/unix"
)

func WriteTar(tw *tar.Writer, entries []Entry, st *cas.Store) error {
	for _, e := range entries {
		hdr, ok := TarHeader(e)
		if !ok {
			continue
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		for _, c := range e.Chunks {
			data, err := st.Get(c.Hash, c.Length)
			if err != nil {
				return err
			}
			if _, err := tw.Write(data); err != nil {
				return err
			}
		}
	}
	return tw.Close()
}

func TarHeader(e Entry) (*tar.Header, bool) {
	hdr := &tar.Header{
		Name: e.Path, Mode: int64(e.Mode), Uid: int(e.UID), Gid: int(e.GID),
		ModTime: time.Unix(e.Mtime, 0), Format: tar.FormatPAX,
	}
	switch e.Kind {
	case Whiteout:
		dir, base := path.Split(e.Path)
		hdr.Name, hdr.Typeflag, hdr.Mode = dir+whiteoutPrefix+base, tar.TypeReg, 0o644
	case Opaque:
		hdr.Name, hdr.Typeflag, hdr.Mode = path.Join(e.Path, opaqueMarker), tar.TypeReg, 0o644
	case Dir:
		hdr.Typeflag = tar.TypeDir
		hdr.Name += "/"
		if e.Path == "" {
			return nil, false
		}
	case Reg:
		hdr.Typeflag, hdr.Size = tar.TypeReg, e.Size
	case Symlink:
		hdr.Typeflag, hdr.Linkname = tar.TypeSymlink, e.Link
	case Hardlink:
		hdr.Typeflag, hdr.Linkname = tar.TypeLink, e.Link
	case Char, Block, Fifo:
		hdr.Typeflag = map[Kind]byte{Char: tar.TypeChar, Block: tar.TypeBlock, Fifo: tar.TypeFifo}[e.Kind]
		hdr.Devmajor, hdr.Devminor = int64(unix.Major(e.Rdev)), int64(unix.Minor(e.Rdev))
	}
	for k, v := range e.Xattrs {
		if hdr.PAXRecords == nil {
			hdr.PAXRecords = map[string]string{}
		}
		hdr.PAXRecords["SCHILY.xattr."+k] = string(v)
	}
	return hdr, true
}

func Flatten(root *Node) []Entry {
	var out []Entry
	first := map[*Entry]string{}
	var walk func(n *Node, p string)
	walk = func(n *Node, p string) {
		e := *n.Entry
		e.Path = p
		if prev, ok := first[n.Entry]; ok && e.Kind == Reg {
			e = Entry{Path: p, Kind: Hardlink, Link: prev}
		} else {
			first[n.Entry] = p
		}
		out = append(out, e)
		for _, name := range sortedNames(n) {
			walk(n.Children[name], path.Join(p, name))
		}
	}
	walk(root, "")
	return out
}

func Lookup(root *Node, p string) *Node { return lookup(root, Clean(p)) }

func Rebase(n *Node, dst string) []Entry {
	entries := Flatten(n)
	for i := range entries {
		entries[i].Path = Clean(path.Join(dst, entries[i].Path))
		if entries[i].Kind == Hardlink {
			entries[i].Link = Clean(path.Join(dst, entries[i].Link))
		}
	}
	return entries
}
