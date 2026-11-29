// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rofs

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/image"
)

func TestColdRead(t *testing.T) {
	name, file := os.Getenv("KAITEN_READ_IMAGE"), os.Getenv("KAITEN_READ_FILE")
	if name == "" || os.Getuid() != 0 {
		t.Skip("set KAITEN_READ_IMAGE and KAITEN_READ_FILE and run inside unshare -Urm")
	}
	img, err := image.Get(name)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := image.Tree(img)
	if err != nil {
		t.Fatal(err)
	}
	st, _ := image.Objects()
	dir := t.TempDir()
	srv, err := Mount(dir, tree, st, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Unmount()

	f, err := os.Open(filepath.Join(dir, file))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	start := time.Now()
	n, err := io.Copy(io.Discard, f)
	if err != nil {
		t.Fatal(err)
	}
	d := time.Since(start)
	t.Logf("read %d MB in %v: %.0f MB/s", n>>20, d, float64(n)/1e6/d.Seconds())
}
