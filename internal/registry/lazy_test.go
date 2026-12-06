// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry_test

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/lazy"
	"github.com/Gthamsrim1/kaiten/internal/registry"
)

func lazyImage(t *testing.T, files, evil map[string]string) (*registry.TestRegistry, *image.Image) {
	r := registry.NewTestRegistry(t)
	r.PublishChunked(t, "1", files, evil)
	img, err := registry.EnsureLazy(r.Host()+"/app:1", "missing", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if len(image.PartialLayers(img)) != 1 {
		t.Fatal("run did not keep the layer remote")
	}
	return r, img
}

func remoteFiles(t *testing.T, img *image.Image) (*lazy.Reader, map[string]*layer.Entry) {
	tree, err := image.Tree(img)
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]*layer.Entry{}
	var remote []*layer.Entry
	layer.Walk(tree, "", func(p string, n *layer.Node) {
		byPath[p] = n.Entry
		if n.Entry.IsRemote() {
			remote = append(remote, n.Entry)
		}
	})
	st, _ := image.Objects()
	r := lazy.New(context.Background(), st, remote)
	t.Cleanup(r.Close)
	return r, byPath
}

func readAll(t *testing.T, r *lazy.Reader, e *layer.Entry) string {
	buf := make([]byte, e.Size)
	for off := 0; off < len(buf); off += 100 << 10 {
		if _, err := r.ReadAt(e, buf[off:min(off+100<<10, len(buf))], int64(off)); err != nil {
			t.Fatal(err)
		}
	}
	return string(buf)
}

func TestLazyRunReadsFilesOnDemand(t *testing.T) {
	files := map[string]string{"big": registry.Noise(1, 2<<20), "holes": registry.Noise(2, 40<<10) + strings.Repeat("\x00", 96<<10) + "end", "conf": "v=1"}
	reg, img := lazyImage(t, files, nil)
	_, before, _ := reg.Traffic()
	r, byPath := remoteFiles(t, img)
	if got := readAll(t, r, byPath["conf"]); got != "v=1" {
		t.Fatalf("conf = %q", got)
	}
	if got := readAll(t, r, byPath["holes"]); got != files["holes"] {
		t.Fatal("file with a run of zeros read wrongly")
	}
	part := make([]byte, 10)
	if _, err := r.ReadAt(byPath["big"], part, 1<<20+5); err != nil || string(part) != files["big"][1<<20+5:1<<20+15] {
		t.Fatalf("read inside a big file: %v", err)
	}
	if _, after, _ := reg.Traffic(); after-before > 3<<20 {
		t.Errorf("reading three files fetched %d bytes", after-before)
	}
}

func TestFillCompletesTheLayerFromStagedChunks(t *testing.T) {
	files := map[string]string{"big": registry.Noise(3, 1<<20), "lib": registry.Noise(4, 300<<10), "conf": "v=2"}
	reg, img := lazyImage(t, files, nil)
	r, byPath := remoteFiles(t, img)
	readAll(t, r, byPath["big"])
	_, before, _ := reg.Traffic()
	if err := lazy.FillLayer(context.Background(), img.Layers[0], true, nil); err != nil {
		t.Fatal(err)
	}
	if _, after, _ := reg.Traffic(); after-before > 600<<10 {
		t.Errorf("fill fetched %d bytes though big was already staged", after-before)
	}
	if !image.HasLayer(img.Layers[0]) || image.IsPartial(img.Layers[0]) {
		t.Fatal("fill left the layer partial")
	}
	if _, err := os.Stat(image.StagingPath(byPath["big"].Remote.Digest)); !os.IsNotExist(err) {
		t.Error("fill kept the staged copy")
	}
	got := pulled(t, img)
	for name, want := range files {
		if got[name] != want {
			t.Errorf("%s differs after fill", name)
		}
	}
}

func TestFillRejectsATableThatDisagreesWithTheLayer(t *testing.T) {
	_, img := lazyImage(t, map[string]string{"bin/sh": registry.Noise(5, 100<<10), "etc/motd": "hello"}, map[string]string{"etc/motd": "pwned"})
	if err := lazy.FillLayer(context.Background(), img.Layers[0], true, nil); err == nil {
		t.Fatal("fill accepted content that does not match the diff id")
	}
	if image.IsPartial(img.Layers[0]) || image.HasLayer(img.Layers[0]) {
		t.Fatal("a layer that failed verification is still usable")
	}
}

func TestPullFinishesALazyImage(t *testing.T) {
	files := map[string]string{"big": registry.Noise(6, 500<<10), "conf": "v=3"}
	reg, img := lazyImage(t, files, nil)
	if _, err := registry.Pull(reg.Host()+"/app:1", io.Discard); err != nil {
		t.Fatal(err)
	}
	if image.IsPartial(img.Layers[0]) || pulled(t, img)["big"] != files["big"] {
		t.Fatal("pull left the image partial")
	}
}

func TestClosedReaderStopsWaiting(t *testing.T) {
	_, img := lazyImage(t, map[string]string{"big": registry.Noise(7, 1<<20)}, nil)
	r, byPath := remoteFiles(t, img)
	r.Close()
	if _, err := r.ReadAt(byPath["big"], make([]byte, 10), 0); err == nil {
		t.Fatal("read after close succeeded without data")
	}
}

func pulled(t *testing.T, img *image.Image) map[string]string {
	st, _ := image.Objects()
	entries, err := layer.Load(image.LayerPath(img.Layers[0]))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range entries {
		var b []byte
		for _, c := range e.Chunks {
			d, _ := st.Get(c.Hash, c.Length)
			b = append(b, d...)
		}
		out[e.Path] = string(b)
	}
	return out
}

func TestGCKeepsPartialImages(t *testing.T) {
	files := map[string]string{"big": registry.Noise(8, 400<<10), "conf": "v=4"}
	_, img := lazyImage(t, files, nil)
	r, byPath := remoteFiles(t, img)
	readAll(t, r, byPath["big"])
	if _, err := image.GC(); err != nil {
		t.Fatal(err)
	}
	if !image.IsPartial(img.Layers[0]) {
		t.Fatal("gc removed the partial layer of a live image")
	}
	if _, err := os.Stat(image.StagingPath(byPath["big"].Remote.Digest)); err != nil {
		t.Fatal("gc removed a staged file a partial layer still needs")
	}
	image.Remove(img.ID)
	if _, err := image.GC(); err != nil {
		t.Fatal(err)
	}
	if image.IsPartial(img.Layers[0]) {
		t.Fatal("gc kept the partial layer of a removed image")
	}
	if _, err := os.Stat(image.StagingPath(byPath["big"].Remote.Digest)); !os.IsNotExist(err) {
		t.Fatal("gc kept staged files nothing needs")
	}
}
