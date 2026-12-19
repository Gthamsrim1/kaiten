// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layer

import (
	"archive/tar"
	"bufio"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/nstest"
	"github.com/klauspost/compress/gzip"
	"github.com/klauspost/compress/zstd"
	"golang.org/x/sys/unix"
)

func allKinds(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	write := func(h *tar.Header, body string) {
		h.Size = int64(len(body))
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(body))
	}
	write(&tar.Header{Name: "./", Typeflag: tar.TypeDir, Mode: 0o755}, "")
	write(&tar.Header{Name: "bin/", Typeflag: tar.TypeDir, Mode: 0o755, Uid: 1, Gid: 2}, "")
	write(&tar.Header{Name: "bin/ping", Typeflag: tar.TypeReg, Mode: 0o4755, Format: tar.FormatPAX,
		PAXRecords: map[string]string{"SCHILY.xattr.security.capability": "\x01\x02"}}, "elf")
	write(&tar.Header{Name: "bin/sh", Typeflag: tar.TypeSymlink, Linkname: "/bin/busybox"}, "")
	write(&tar.Header{Name: "bin/pong", Typeflag: tar.TypeLink, Linkname: "bin/ping"}, "")
	write(&tar.Header{Name: "dev/null", Typeflag: tar.TypeChar, Devmajor: 1, Devminor: 3, Mode: 0o666}, "")
	write(&tar.Header{Name: "dev/sda", Typeflag: tar.TypeBlock, Devmajor: 8, Mode: 0o660}, "")
	write(&tar.Header{Name: "run/fifo", Typeflag: tar.TypeFifo, Mode: 0o600}, "")
	write(&tar.Header{Name: "skip", Typeflag: tar.TypeXGlobalHeader}, "")
	tw.Close()
	return buf.Bytes()
}

func TestFromTarKinds(t *testing.T) {
	st, _ := cas.Open(t.TempDir())
	entries, err := FromTar(bytes.NewReader(allKinds(t)), st, testBudget())
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]Entry{}
	for _, e := range entries {
		byPath[e.Path] = e
	}
	check := func(p string, kind Kind) Entry {
		e, ok := byPath[p]
		if !ok || e.Kind != kind {
			t.Errorf("%s: %+v", p, e)
		}
		return e
	}
	check("", Dir)
	if e := check("bin", Dir); e.UID != 1 || e.GID != 2 {
		t.Errorf("owner %d:%d", e.UID, e.GID)
	}
	if e := check("bin/ping", Reg); e.Mode != 0o4755 || e.Size != 3 || string(e.Xattrs["security.capability"]) != "\x01\x02" {
		t.Errorf("ping: mode %o size %d xattrs %v", e.Mode, e.Size, e.Xattrs)
	}
	if e := check("bin/sh", Symlink); e.Link != "/bin/busybox" {
		t.Errorf("symlink target %q", e.Link)
	}
	if e := check("bin/pong", Hardlink); e.Link != "bin/ping" {
		t.Errorf("hardlink target %q", e.Link)
	}
	if e := check("dev/null", Char); unix.Major(e.Rdev) != 1 || unix.Minor(e.Rdev) != 3 {
		t.Errorf("rdev %d:%d", unix.Major(e.Rdev), unix.Minor(e.Rdev))
	}
	check("dev/sda", Block)
	check("run/fifo", Fifo)
	if _, ok := byPath["skip"]; ok {
		t.Error("global header became an entry")
	}
}

func TestWriteTarRoundTrip(t *testing.T) {
	st, _ := cas.Open(t.TempDir())
	entries, _ := FromTar(bytes.NewReader(allKinds(t)), st, testBudget())
	entries = append(entries, Entry{Path: "etc/gone", Kind: Whiteout}, Entry{Path: "var/cache", Kind: Opaque})

	var buf bytes.Buffer
	if err := WriteTar(tar.NewWriter(&buf), entries, st); err != nil {
		t.Fatal(err)
	}
	again, err := FromTar(&buf, st, testBudget())
	if err != nil {
		t.Fatal(err)
	}
	strip := func(es []Entry) map[string]Entry {
		m := map[string]Entry{}
		for _, e := range es {
			if e.Path != "" {
				e.Mtime = 0
				m[e.Path+string(rune('0'+e.Kind))] = e
			}
		}
		return m
	}
	if a, b := strip(entries), strip(again); !reflect.DeepEqual(a, b) {
		t.Errorf("round trip differs:\n%v\n%v", a, b)
	}
}

func TestDecompress(t *testing.T) {
	data := []byte("plain tar bytes")
	var gz, zs bytes.Buffer
	gw := gzip.NewWriter(&gz)
	gw.Write(data)
	gw.Close()
	zw, _ := zstd.NewWriter(&zs)
	zw.Write(data)
	zw.Close()

	for name, in := range map[string][]byte{"plain": data, "gzip": gz.Bytes(), "zstd": zs.Bytes()} {
		r, err := Decompress(bufio.NewReader(bytes.NewReader(in)))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got, _ := io.ReadAll(r); !bytes.Equal(got, data) {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

func TestMergeReplacement(t *testing.T) {
	file := func(p string) Entry { return Entry{Path: p, Kind: Reg} }
	dir := func(p string) Entry { return Entry{Path: p, Kind: Dir, Mode: 0o700} }
	root := Merge(
		[]Entry{file("a/b/c"), file("x"), dir("y"), file("y/inner")},
		[]Entry{dir("x"), file("y"), {Path: "nothing/here", Kind: Whiteout}, dir("a")},
	)
	if n := Lookup(root, "x"); n == nil || n.Children == nil {
		t.Error("directory did not replace file")
	}
	if n := Lookup(root, "y"); n == nil || n.Children != nil {
		t.Error("file did not replace directory")
	}
	if n := Lookup(root, "a"); n.Entry.Mode != 0o700 || Lookup(root, "a/b/c") == nil {
		t.Error("re-adding a directory must update it and keep its children")
	}
	if Lookup(root, "/a/b/../b/c") == nil {
		t.Error("Lookup does not clean paths")
	}
	var order []string
	Walk(root, "", func(p string, _ *Node) { order = append(order, p) })
	if !reflect.DeepEqual(order, []string{"", "a", "a/b", "a/b/c", "x", "y"}) {
		t.Errorf("walk order %v", order)
	}
}

func TestFlattenRebase(t *testing.T) {
	entries := []Entry{
		{Path: "out", Kind: Dir, Mode: 0o755},
		{Path: "out/app", Kind: Reg, Size: 3},
		{Path: "out/app2", Kind: Hardlink, Link: "out/app"},
	}
	n := Lookup(Merge(entries), "out")
	got := Rebase(n, "/usr/local/bin")
	paths := []string{}
	for _, e := range got {
		paths = append(paths, e.Path)
	}
	if !reflect.DeepEqual(paths, []string{"usr/local/bin", "usr/local/bin/app", "usr/local/bin/app2"}) {
		t.Fatalf("paths %v", paths)
	}
	if got[2].Kind != Hardlink || got[2].Link != "usr/local/bin/app" {
		t.Errorf("hardlink not rebased: %+v", got[2])
	}
	file := Rebase(Lookup(Merge(entries), "out/app"), "/bin/tool")
	if len(file) != 1 || file[0].Path != "bin/tool" || file[0].Kind != Reg {
		t.Errorf("single file rebase %+v", file)
	}
}

func TestFromDir(t *testing.T) {
	src := t.TempDir()
	os.MkdirAll(filepath.Join(src, "etc"), 0o750)
	os.WriteFile(filepath.Join(src, "etc/conf"), []byte("v=1"), 0o600)
	os.Link(filepath.Join(src, "etc/conf"), filepath.Join(src, "etc/conf.bak"))
	os.Symlink("conf", filepath.Join(src, "etc/link"))
	syscall.Mkfifo(filepath.Join(src, "pipe"), 0o644)

	st, _ := cas.Open(t.TempDir())
	entries, err := FromDir(src, st)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]Kind{}
	for _, e := range entries {
		kinds[e.Path] = e.Kind
		if e.Path == "etc/conf" && (e.Size != 3 || e.Mode != 0o600) {
			t.Errorf("conf: %+v", e)
		}
	}
	want := map[string]Kind{"": Dir, "etc": Dir, "etc/conf": Reg, "etc/conf.bak": Hardlink, "etc/link": Symlink, "pipe": Fifo}
	if !reflect.DeepEqual(kinds, want) {
		t.Errorf("kinds = %v", kinds)
	}
}

func TestFromUpper(t *testing.T) {
	if !nstest.Inside(t, false) {
		return
	}
	base := t.TempDir()
	lower, upper, work, merged := filepath.Join(base, "l"), filepath.Join(base, "u"), filepath.Join(base, "w"), filepath.Join(base, "m")
	for _, d := range []string{lower, upper, work, merged, filepath.Join(lower, "cache")} {
		os.MkdirAll(d, 0o755)
	}
	os.WriteFile(filepath.Join(lower, "old"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(lower, "cache/a"), []byte("x"), 0o644)
	opts := "lowerdir=" + lower + ",upperdir=" + upper + ",workdir=" + work + ",userxattr"
	if err := unix.Mount("overlay", merged, "overlay", 0, opts); err != nil {
		t.Skip("overlay not available:", err)
	}
	os.Remove(filepath.Join(merged, "old"))
	os.RemoveAll(filepath.Join(merged, "cache"))
	os.Mkdir(filepath.Join(merged, "cache"), 0o755)
	os.WriteFile(filepath.Join(merged, "cache/b"), []byte("new"), 0o644)
	unix.Unmount(merged, 0)

	st, _ := cas.Open(t.TempDir())
	entries, err := FromUpper(upper, st)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Kind{}
	for _, e := range entries {
		got[e.Path+"/"+string(rune('0'+e.Kind))] = e.Kind
		if len(e.Xattrs) > 0 {
			t.Errorf("%s kept overlay xattrs %v", e.Path, e.Xattrs)
		}
	}
	for _, want := range []string{"old/" + string(rune('0'+Whiteout)), "cache/" + string(rune('0'+Opaque)), "cache/b/" + string(rune('0'+Reg))} {
		if _, ok := got[want]; !ok {
			t.Errorf("missing %s in %v", want, got)
		}
	}

	root := Merge([]Entry{{Path: "old", Kind: Reg}, {Path: "cache/a", Kind: Reg}}, entries)
	if Lookup(root, "old") != nil || Lookup(root, "cache/a") != nil || Lookup(root, "cache/b") == nil {
		t.Error("committed layer does not reproduce the container's view")
	}
}
