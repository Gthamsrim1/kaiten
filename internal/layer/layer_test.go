// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layer

import (
	"archive/tar"
	"bytes"
	"path/filepath"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/cas"
)

type member struct {
	name, body, link string
	typ              byte
}

func makeLayer(t *testing.T, st *cas.Store, members ...member) []Entry {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, m := range members {
		hdr := &tar.Header{Name: m.name, Typeflag: m.typ, Mode: 0o644, Size: int64(len(m.body)), Linkname: m.link}
		if m.typ == tar.TypeDir {
			hdr.Mode = 0o755
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(m.body))
	}
	tw.Close()

	entries, err := FromTar(&buf, st, testBudget())
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func TestMergeWhiteoutsOpaqueAndHardlinks(t *testing.T) {
	st, _ := cas.Open(t.TempDir())

	base := makeLayer(t, st,
		member{name: "etc/", typ: tar.TypeDir},
		member{name: "etc/passwd", body: "root", typ: tar.TypeReg},
		member{name: "etc/shadow", body: "x", typ: tar.TypeReg},
		member{name: "var/cache/a", body: "a", typ: tar.TypeReg},
		member{name: "bin/sh", body: "elf", typ: tar.TypeReg},
		member{name: "bin/ash", link: "bin/sh", typ: tar.TypeLink},
	)
	top := makeLayer(t, st,
		member{name: "var/cache/b", body: "b", typ: tar.TypeReg},
		member{name: "var/cache/.wh..wh..opq", typ: tar.TypeReg},
		member{name: "etc/.wh.shadow", typ: tar.TypeReg},
		member{name: "../../escape", body: "no", typ: tar.TypeReg},
	)

	root := Merge(base, top)

	if lookup(root, "etc/shadow") != nil {
		t.Error("whiteout did not remove etc/shadow")
	}
	if lookup(root, "etc/passwd") == nil {
		t.Error("etc/passwd missing")
	}
	if lookup(root, "var/cache/a") != nil {
		t.Error("opaque dir kept lower-layer child")
	}
	if lookup(root, "var/cache/b") == nil {
		t.Error("opaque dir dropped same-layer child")
	}
	if lookup(root, "escape") == nil {
		t.Error("../ member should be rooted, not dropped")
	}
	if lookup(root, "bin/ash").Entry != lookup(root, "bin/sh").Entry {
		t.Error("hardlink does not share its target's entry")
	}
}

func TestSaveLoad(t *testing.T) {
	st, _ := cas.Open(t.TempDir())
	entries := makeLayer(t, st, member{name: "a/b", body: "hello", typ: tar.TypeReg})

	p := filepath.Join(t.TempDir(), "l")
	if err := Save(p, entries); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Path != "a/b" || got[0].Size != 5 || len(got[0].Chunks) != 1 {
		t.Fatalf("unexpected entries: %+v", got)
	}
}
