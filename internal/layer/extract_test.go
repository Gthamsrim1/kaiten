// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layer

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/cas"
)

func TestExtractRestoresATree(t *testing.T) {
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "out")
	os.MkdirAll(filepath.Join(src, "locked/deep"), 0o755)
	os.WriteFile(filepath.Join(src, "locked/deep/f"), make([]byte, 3<<20), 0o640)
	os.WriteFile(filepath.Join(src, "empty"), nil, 0o4755)
	os.Chmod(filepath.Join(src, "empty"), 0o755|os.ModeSetuid)
	os.Link(filepath.Join(src, "empty"), filepath.Join(src, "linked"))
	os.Symlink("/etc/passwd", filepath.Join(src, "out"))
	syscall.Mkfifo(filepath.Join(src, "pipe"), 0o600)
	syscall.Setxattr(filepath.Join(src, "empty"), "user.note", []byte("kept"), 0)
	os.Chmod(filepath.Join(src, "locked"), 0o550)
	defer os.Chmod(filepath.Join(src, "locked"), 0o755)

	st, _ := cas.Open(t.TempDir())
	want, err := FromDir(src, st)
	if err != nil {
		t.Fatal(err)
	}
	if err := Extract(want, dst, st); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(filepath.Join(dst, "locked"), 0o755)
	got, err := FromDir(dst, st)
	if err != nil {
		t.Fatal(err)
	}
	for i := range min(len(got), len(want)) {
		if want[i].Kind == Symlink {
			got[i].Mtime = want[i].Mtime
		}
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("restored %+v, want %+v", got[i], want[i])
		}
	}
	if len(got) != len(want) {
		t.Errorf("%d entries, want %d", len(got), len(want))
	}
}

func TestExtractStaysInside(t *testing.T) {
	st, _ := cas.Open(t.TempDir())
	ref, size, _ := StoreChunks(strings.NewReader("pwned"), st)
	st.Flush()
	outside := t.TempDir()
	file := func(p string) Entry { return Entry{Path: p, Kind: Reg, Mode: 0o644, Chunks: ref, Size: size} }
	root := Entry{Kind: Dir, Mode: 0o755}
	for name, entries := range map[string][]Entry{
		"through a symlink": {root, {Path: "a", Kind: Symlink, Link: outside}, file("a/x")},
		"parent path":       {root, file("../x")},
		"hard link out":     {root, {Path: "h", Kind: Hardlink, Link: "../../etc/passwd"}},
		"chmod a symlink":   {root, {Path: "a", Kind: Symlink, Link: outside}, {Path: "a", Kind: Dir, Mode: 0}},
	} {
		if err := Extract(entries, filepath.Join(t.TempDir(), "d"), st); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if left, err := os.ReadDir(outside); err != nil || len(left) > 0 {
			t.Fatalf("%s: wrote outside the target: %v %v", name, left, err)
		}
	}
}
