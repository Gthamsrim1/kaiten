// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rofs

import (
	"context"
	"sort"
	"sync/atomic"
	"syscall"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

type node struct {
	fs.Inode
	e      *layer.Entry
	st     *cas.Store
	nlink  uint32
	squash bool
	remote Remote
	offs   []int64
	next   atomic.Int64
	fill   atomic.Pointer[filler]
}

var (
	_ fs.NodeGetattrer   = (*node)(nil)
	_ fs.NodeOpener      = (*node)(nil)
	_ fs.NodeReader      = (*node)(nil)
	_ fs.NodeReadlinker  = (*node)(nil)
	_ fs.NodeGetxattrer  = (*node)(nil)
	_ fs.NodeListxattrer = (*node)(nil)
)

func (n *node) Getattr(_ context.Context, _ fs.FileHandle, out *fuse.AttrOut) syscall.Errno {
	e := n.e
	out.Mode = kindMode(e.Kind) | e.Mode
	out.Size = uint64(e.Size)
	if e.Kind == layer.Symlink {
		out.Size = uint64(len(e.Link))
	}
	out.Blocks = (out.Size + 511) / 512
	out.Nlink = n.nlink
	out.Rdev = uint32(e.Rdev)
	if !n.squash {
		out.Uid, out.Gid = e.UID, e.GID
	}
	out.SetTimes(nil, timeOf(e.Mtime), timeOf(e.Mtime))
	return 0
}

func (n *node) Open(_ context.Context, flags uint32) (fs.FileHandle, uint32, syscall.Errno) {
	if flags&(syscall.O_WRONLY|syscall.O_RDWR) != 0 {
		return nil, 0, syscall.EROFS
	}
	if n.remote != nil {
		n.remote.Open(n.e)
	} else {
		n.startFill()
	}
	return nil, fuse.FOPEN_KEEP_CACHE, 0
}

func (n *node) Read(_ context.Context, _ fs.FileHandle, dest []byte, off int64) (fuse.ReadResult, syscall.Errno) {
	if off >= n.e.Size {
		return fuse.ReadResultData(nil), 0
	}
	if n.remote != nil {
		m, err := n.remote.ReadAt(n.e, dest, off)
		if err != nil {
			return nil, syscall.EIO
		}
		return fuse.ReadResultData(dest[:m]), 0
	}
	if f := n.fill.Load(); f != nil {
		f.readerAt(off + int64(len(dest)))
	}

	i := sort.Search(len(n.offs), func(i int) bool { return n.offs[i] > off }) - 1
	filled := 0

	for ; i < len(n.e.Chunks) && filled < len(dest); i++ {
		c := n.e.Chunks[i]
		m, err := n.st.ReadAt(c.Hash, c.Length, off+int64(filled)-n.offs[i], dest[filled:])
		if err != nil {
			return nil, syscall.EIO
		}
		filled += m
	}

	if n.next.Swap(off+int64(filled)) == off {
		for j := i; j < len(n.e.Chunks) && j < i+readAhead; j++ {
			n.st.Prefetch(n.e.Chunks[j].Hash, n.e.Chunks[j].Length)
		}
	}
	return fuse.ReadResultData(dest[:filled]), 0
}

const readAhead = 16

func (n *node) Readlink(context.Context) ([]byte, syscall.Errno) {
	return []byte(n.e.Link), 0
}

func (n *node) Getxattr(_ context.Context, attr string, dest []byte) (uint32, syscall.Errno) {
	v, ok := n.e.Xattrs[attr]
	if !ok {
		return 0, syscall.ENODATA
	}
	if len(dest) < len(v) {
		return uint32(len(v)), syscall.ERANGE
	}
	return uint32(copy(dest, v)), 0
}

func (n *node) Listxattr(_ context.Context, dest []byte) (uint32, syscall.Errno) {
	var list []byte
	for k := range n.e.Xattrs {
		list = append(append(list, k...), 0)
	}
	if len(dest) < len(list) {
		return uint32(len(list)), syscall.ERANGE
	}
	return uint32(copy(dest, list)), 0
}
