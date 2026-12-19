// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layer

import (
	"archive/tar"
	"bytes"
	"fmt"
	"math/rand"
	"path/filepath"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/cas"
)

func tarball(n, size int) []byte {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	body := make([]byte, size)
	r := rand.New(rand.NewSource(1))
	for i := 0; i < n; i++ {
		r.Read(body[:size/2])
		tw.WriteHeader(&tar.Header{Name: fmt.Sprintf("usr/lib/d%d/f%d", i%50, i), Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(size)})
		tw.Write(body)
	}
	tw.Close()
	return buf.Bytes()
}

func BenchmarkFromTar(b *testing.B) {
	data := tarball(500, 40<<10)
	b.SetBytes(int64(len(data)))
	for i := 0; i < b.N; i++ {
		st, _ := cas.Open(b.TempDir())
		if _, err := FromTar(bytes.NewReader(data), st, testBudget()); err != nil {
			b.Fatal(err)
		}
	}
}

func entries(n int, prefix string) []Entry {
	out := make([]Entry, n)
	for i := range out {
		out[i] = Entry{Path: fmt.Sprintf("%s/d%d/f%d", prefix, i%100, i), Kind: Reg, Mode: 0o644}
	}
	return out
}

func BenchmarkMerge5x5000(b *testing.B) {
	stack := make([][]Entry, 5)
	for i := range stack {
		stack[i] = entries(5000, fmt.Sprintf("usr/l%d", i%3))
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		Merge(stack...)
	}
}

func BenchmarkSaveLoad20000(b *testing.B) {
	e := entries(20000, "usr")
	p := filepath.Join(b.TempDir(), "l")
	for i := 0; i < b.N; i++ {
		if err := Save(p, e); err != nil {
			b.Fatal(err)
		}
		if _, err := Load(p); err != nil {
			b.Fatal(err)
		}
	}
}
