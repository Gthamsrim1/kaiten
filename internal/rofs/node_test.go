// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rofs

import (
	"bytes"
	"context"
	"math/rand"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/nstest"
	"github.com/hanwen/go-fuse/v2/fuse"
)

func fileEntry(t *testing.T, st *cas.Store, path string, data []byte) layer.Entry {
	t.Helper()
	refs, size, err := layer.StoreChunks(bytes.NewReader(data), st)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	return layer.Entry{Path: path, Kind: layer.Reg, Mode: 0o640, UID: 7, GID: 8, Size: size, Chunks: refs, Mtime: 1700000000}
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	rand.New(rand.NewSource(int64(n))).Read(b)
	return b
}

func TestReadAcrossChunks(t *testing.T) {
	st, _ := cas.Open(t.TempDir())
	data := randomBytes(3<<20 + 123)
	e := fileEntry(t, st, "big", data)
	if len(e.Chunks) < 4 {
		t.Fatalf("want several chunks, got %d", len(e.Chunks))
	}
	b := &builder{st: st, links: map[*layer.Entry]uint32{&e: 1}}
	n := b.newNode(&e)

	for _, c := range []struct{ off, size int }{
		{0, 4096}, {1 << 20, 128 << 10}, {len(data) - 100, 4096}, {12345, 700000}, {len(data), 10},
	} {
		dest := make([]byte, c.size)
		res, errno := n.Read(context.Background(), nil, dest, int64(c.off))
		if errno != 0 {
			t.Fatalf("read at %d: %v", c.off, errno)
		}
		got, _ := res.Bytes(nil)
		end := min(c.off+c.size, len(data))
		if !bytes.Equal(got, data[c.off:end]) {
			t.Errorf("read %d bytes at %d: wrong data (%d bytes)", c.size, c.off, len(got))
		}
	}
}

func TestNodeAttributes(t *testing.T) {
	st, _ := cas.Open(t.TempDir())
	e := fileEntry(t, st, "f", []byte("hello"))
	e.Xattrs = map[string][]byte{"security.capability": {1, 2, 3}, "user.k": []byte("v")}
	link := layer.Entry{Path: "l", Kind: layer.Symlink, Link: "target/path", Mode: 0o777}
	b := &builder{st: st, links: map[*layer.Entry]uint32{&e: 2}}
	ctx := context.Background()

	var out fuse.AttrOut
	f := b.newNode(&e)
	f.Getattr(ctx, nil, &out)
	if out.Mode != syscall.S_IFREG|0o640 || out.Size != 5 || out.Nlink != 2 || out.Uid != 7 || out.Gid != 8 || out.Mtime != 1700000000 {
		t.Errorf("attr = %+v", out.Attr)
	}
	b.squash = true
	out = fuse.AttrOut{}
	b.newNode(&e).Getattr(ctx, nil, &out)
	if out.Uid != 0 || out.Gid != 0 {
		t.Errorf("squash kept owner %d:%d", out.Uid, out.Gid)
	}

	l := b.newNode(&link)
	out = fuse.AttrOut{}
	l.Getattr(ctx, nil, &out)
	if target, _ := l.Readlink(ctx); string(target) != "target/path" || out.Size != 11 || out.Mode&syscall.S_IFMT != syscall.S_IFLNK {
		t.Errorf("symlink: %q size %d mode %o", target, out.Size, out.Mode)
	}

	if _, _, errno := f.Open(ctx, syscall.O_RDWR); errno != syscall.EROFS {
		t.Errorf("open for writing = %v, want EROFS", errno)
	}
	if _, flags, errno := f.Open(ctx, syscall.O_RDONLY); errno != 0 || flags&fuse.FOPEN_KEEP_CACHE == 0 {
		t.Errorf("open read-only = %v flags %x", errno, flags)
	}

	buf := make([]byte, 64)
	if n, errno := f.Getxattr(ctx, "user.k", buf); errno != 0 || string(buf[:n]) != "v" {
		t.Errorf("getxattr = %q %v", buf[:n], errno)
	}
	if _, errno := f.Getxattr(ctx, "user.missing", buf); errno != syscall.ENODATA {
		t.Errorf("missing xattr = %v", errno)
	}
	if n, errno := f.Getxattr(ctx, "security.capability", buf[:1]); errno != syscall.ERANGE || n != 3 {
		t.Errorf("small buffer = %d %v, want ERANGE with size", n, errno)
	}
	if n, errno := f.Listxattr(ctx, buf); errno != 0 || n != uint32(len("security.capability")+1+len("user.k")+1) {
		t.Errorf("listxattr = %d %v", n, errno)
	}
}

func TestKindMode(t *testing.T) {
	for k, want := range map[layer.Kind]uint32{
		layer.Dir: syscall.S_IFDIR, layer.Reg: syscall.S_IFREG, layer.Symlink: syscall.S_IFLNK,
		layer.Char: syscall.S_IFCHR, layer.Block: syscall.S_IFBLK, layer.Fifo: syscall.S_IFIFO,
	} {
		if got := kindMode(k); got != want {
			t.Errorf("kind %d: %o", k, got)
		}
	}
}

func TestMountedTree(t *testing.T) {
	if !nstest.Inside(t, false) {
		return
	}
	st, _ := cas.Open(t.TempDir())
	data := randomBytes(1<<20 + 5)
	f := fileEntry(t, st, "usr/bin/tool", data)
	f.Mode, f.UID, f.GID = 0o755, 0, 0
	entries := []layer.Entry{
		{Path: "usr", Kind: layer.Dir, Mode: 0o755},
		{Path: "usr/bin", Kind: layer.Dir, Mode: 0o755},
		f,
		{Path: "usr/bin/alias", Kind: layer.Hardlink, Link: "usr/bin/tool"},
		{Path: "bin", Kind: layer.Symlink, Link: "usr/bin", Mode: 0o777},
		{Path: "secret", Kind: layer.Dir, Mode: 0o700},
	}
	dir := t.TempDir()
	srv, err := Mount(dir, layer.Merge(entries), st, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Unmount()

	got, err := os.ReadFile(filepath.Join(dir, "bin/tool"))
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("read through symlink: %v (%d bytes)", err, len(got))
	}
	a, _ := os.Stat(filepath.Join(dir, "usr/bin/tool"))
	b, _ := os.Stat(filepath.Join(dir, "usr/bin/alias"))
	sa, sb := a.Sys().(*syscall.Stat_t), b.Sys().(*syscall.Stat_t)
	if sa.Ino != sb.Ino || sa.Nlink != 2 {
		t.Errorf("hardlink: inodes %d/%d nlink %d", sa.Ino, sb.Ino, sa.Nlink)
	}
	if a.Mode().Perm() != 0o755 {
		t.Errorf("mode = %v", a.Mode())
	}
	if info, err := os.Stat(filepath.Join(dir, "secret")); err != nil || info.Mode().Perm() != 0o700 || !info.IsDir() {
		t.Errorf("secret dir: %v %v", info, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "new"), nil, 0o644); err == nil {
		t.Error("write to read-only image succeeded")
	}
	names, _ := os.ReadDir(filepath.Join(dir, "usr/bin"))
	if len(names) != 2 {
		t.Errorf("readdir = %v", names)
	}
}
