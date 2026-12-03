// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"crypto/rand"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/project"
)

func TestBuildSurvivesConcurrentGC(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	dir := t.TempDir()

	var stop atomic.Bool
	done := make(chan struct{})
	go func() {
		defer close(done)
		for !stop.Load() {
			image.GC()
		}
	}()

	var built []*image.Image
	for i := 0; i < 15; i++ {
		data := make([]byte, 2<<20)
		rand.Read(data)
		os.WriteFile(filepath.Join(dir, "blob"), data, 0o644)
		recipes := map[string]*project.Recipe{"img": {From: "scratch", Steps: []project.Step{{Copy: "blob /blob"}}}}
		tag := "race-" + strconv.Itoa(i) + ":latest"
		b := &Builder{Dir: dir, Recipes: recipes, Tag: func(string) string { return tag }, Pull: "never", Out: io.Discard}
		img, err := b.Build("img")
		if err != nil {
			t.Fatal(err)
		}
		built = append(built, img)
	}
	stop.Store(true)
	<-done

	st, _ := image.Objects()
	for i, img := range built {
		root, err := image.Tree(img)
		if err != nil {
			t.Fatalf("image %d: %v", i, err)
		}
		for _, c := range layer.Lookup(root, "blob").Entry.Chunks {
			if !st.Has(c.Hash) {
				t.Fatalf("image %d lost a chunk to a concurrent GC", i)
			}
		}
	}
}

func TestRebuildOfOrphanedChunksSurvivesConcurrentGC(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	dir := t.TempDir()
	data := make([]byte, 4<<20)
	rand.Read(data)
	os.WriteFile(filepath.Join(dir, "blob"), data, 0o644)
	recipes := map[string]*project.Recipe{"img": {From: "scratch", Steps: []project.Step{{Copy: "blob /blob"}}}}
	build := func() *image.Image {
		b := &Builder{Dir: dir, Recipes: recipes, Tag: func(string) string { return "orphan:latest" }, Pull: "never", Out: io.Discard}
		img, err := b.Build("img")
		if err != nil {
			t.Fatal(err)
		}
		return img
	}

	var stop atomic.Bool
	done := make(chan struct{})
	go func() {
		defer close(done)
		for !stop.Load() {
			image.GC()
		}
	}()
	var img *image.Image
	for range 20 {
		img = build()
		image.Untag("orphan:latest")
		image.Remove(img.ID)
		PruneCache(0, func(string) bool { return false })
		img = build()
	}
	stop.Store(true)
	<-done
	image.GC()

	st, _ := image.Objects()
	root, err := image.Tree(img)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range layer.Lookup(root, "blob").Entry.Chunks {
		if !st.Has(c.Hash) {
			t.Fatal("a concurrent GC deleted a chunk that a rebuild reused")
		}
	}
}
