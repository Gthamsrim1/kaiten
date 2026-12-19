// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layer

import (
	"archive/tar"
	"bytes"
	"strings"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/cas"
)

func FuzzFromTar(f *testing.F) {
	for _, s := range [][2]string{
		{"../../etc/passwd", ""}, {"/abs/path", ""}, {"a/../../b", ""}, {".wh..", ""},
		{"a/.wh..", ""}, {".wh.", ""}, {"a/.wh..wh..opq", ""}, {"link", "../../../../etc/shadow"},
		{"hard", "../../outside"}, {"./././", ""}, {"", ""}, {"a//b///c", "/"},
	} {
		for _, typ := range []byte{tar.TypeReg, tar.TypeDir, tar.TypeSymlink, tar.TypeLink} {
			f.Add(s[0], s[1], typ, []byte("data"))
		}
	}
	f.Fuzz(func(t *testing.T, name, link string, typ byte, body []byte) {
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		hdr := &tar.Header{Name: name, Linkname: link, Typeflag: typ, Mode: 0o644}
		if typ == tar.TypeReg {
			hdr.Size = int64(len(body))
		}
		if tw.WriteHeader(hdr) != nil {
			return
		}
		if typ == tar.TypeReg {
			tw.Write(body)
		}
		tw.Close()

		st, _ := cas.Open(t.TempDir())
		entries, err := FromTar(&buf, st, testBudget())
		if err != nil {
			return
		}
		for _, e := range entries {
			if escapes(e.Path) || e.Kind == Hardlink && escapes(e.Link) {
				t.Fatalf("entry %q (link %q) from header %q escapes the root", e.Path, e.Link, name)
			}
		}
		Merge(entries, entries)
	})
}

func escapes(p string) bool {
	return p != Clean(p) || p == ".." || strings.HasPrefix(p, "../") || strings.HasPrefix(p, "/")
}
