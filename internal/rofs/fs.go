// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rofs

import (
	"context"
	"syscall"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

type Options struct {
	Squash bool
	Remote Remote
}

type Remote interface {
	Open(e *layer.Entry)
	ReadAt(e *layer.Entry, dst []byte, off int64) (int, error)
}

func Mount(dir string, root *layer.Node, st *cas.Store, opts Options) (*fuse.Server, error) {
	forever := 24 * time.Hour
	b := &builder{st: st, squash: opts.Squash, remote: opts.Remote, inodes: map[*layer.Entry]*fs.Inode{}, links: map[*layer.Entry]uint32{}}
	layer.Walk(root, "", func(_ string, n *layer.Node) { b.links[n.Entry]++ })

	top := &rootNode{node: b.newNode(root.Entry)}
	top.onAdd = func(ctx context.Context) {
		b.fill(ctx, &top.Inode, root)
		b.inodes, b.links, top.onAdd = nil, nil, nil
	}

	return fs.Mount(dir, top, &fs.Options{
		EntryTimeout:    &forever,
		AttrTimeout:     &forever,
		NegativeTimeout: &forever,
		MountOptions: fuse.MountOptions{
			AllowOther:        true,
			DirectMountStrict: true,
			FsName:            "kaiten",
			Name:              "kaiten",
			Options:           []string{"ro", "default_permissions"},
			MaxReadAhead:      1 << 20,
			MaxWrite:          1 << 20,
		},
	})
}

type rootNode struct {
	*node
	onAdd func(context.Context)
}

func (r *rootNode) OnAdd(ctx context.Context) { r.onAdd(ctx) }

type builder struct {
	st     *cas.Store
	squash bool
	remote Remote
	ino    uint64
	inodes map[*layer.Entry]*fs.Inode
	links  map[*layer.Entry]uint32
}

func (b *builder) newNode(e *layer.Entry) *node {
	n := &node{e: e, st: b.st, squash: b.squash, nlink: b.links[e]}
	if e.IsRemote() {
		n.remote = b.remote
	}
	var off int64
	for _, c := range e.Chunks {
		n.offs = append(n.offs, off)
		off += int64(c.Length)
	}
	if e.Kind == layer.Dir {
		n.nlink = 2
	}
	return n
}

func (b *builder) fill(ctx context.Context, parent *fs.Inode, dir *layer.Node) {
	for name, child := range dir.Children {
		inode, ok := b.inodes[child.Entry]
		if !ok {
			b.ino++
			inode = parent.NewPersistentInode(ctx, b.newNode(child.Entry), fs.StableAttr{Mode: kindMode(child.Entry.Kind), Ino: b.ino + 1})
			if child.Children == nil {
				b.inodes[child.Entry] = inode
			} else {
				b.fill(ctx, inode, child)
			}
		}
		parent.AddChild(name, inode, false)
	}
}

func kindMode(k layer.Kind) uint32 {
	switch k {
	case layer.Dir:
		return syscall.S_IFDIR
	case layer.Symlink:
		return syscall.S_IFLNK
	case layer.Char:
		return syscall.S_IFCHR
	case layer.Block:
		return syscall.S_IFBLK
	case layer.Fifo:
		return syscall.S_IFIFO
	}
	return syscall.S_IFREG
}

func timeOf(sec int64) *time.Time {
	t := time.Unix(sec, 0)
	return &t
}
