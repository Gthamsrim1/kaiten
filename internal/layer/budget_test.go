// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layer

import (
	"archive/tar"
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/cas"
)

func testBudget() *Budget {
	b, err := NewBudget(os.TempDir())
	if err != nil {
		panic(err)
	}
	return b
}

func TestBudgetStopsHostileTars(t *testing.T) {
	st, err := cas.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	archive := func(hdrs ...tar.Header) io.Reader {
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		for _, h := range hdrs {
			tw.WriteHeader(&h)
			tw.Write(make([]byte, h.Size))
		}
		tw.Close()
		return &buf
	}
	file := func(name string, size int64) tar.Header {
		return tar.Header{Name: name, Size: size, Typeflag: tar.TypeReg}
	}
	for _, c := range []struct {
		files, bytes, free int64
		want               string
	}{
		{1, 1 << 40, 1 << 40, "more than 1 files"},
		{10, 80 << 20, 1 << 40, "unpacks to more"},
		{10, 1 << 40, 1 << 20, "almost full"},
		{2, 81 << 20, 1 << 40, ""},
	} {
		b := &Budget{maxFiles: c.files, maxBytes: c.bytes, free: func() (int64, error) { return c.free, nil }}
		_, err := FromTar(archive(file("a", 40<<20), file("b", 41<<20)), st, b)
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("want %q, got %v", c.want, err)
		}
	}
	b := testBudget()
	if b.Add(1, -1, 0) == nil || b.Add(1, 1<<62, 0) == nil || b.Add(1, 1, 1<<40) == nil {
		t.Error("accepted a bad size")
	}
	t.Setenv("KAITEN_MAX_IMAGE_GB", "lots")
	if _, err := NewBudget("/"); err == nil {
		t.Error("accepted a limit that is not a number")
	}
}
