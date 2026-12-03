// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package container

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/image"
)

func TestNewRefusesRemovedImage(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	img, err := image.NewLocal(nil, nil, image.Config{})
	if err != nil {
		t.Fatal(err)
	}
	image.Save(img)
	if _, err := New("ok", Config{Image: "x", ImageID: img.ID}); err != nil {
		t.Fatal(err)
	}
	image.Remove(img.ID)
	if _, err := New("late", Config{Image: "x", ImageID: img.ID}); err == nil {
		t.Fatal("created a container on an image that was just removed")
	}
}

func TestConcurrentRenameToSameName(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	var ids []string
	for range 8 {
		c, err := New("", Config{})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, c.ID)
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Go(func() {
			if Rename(id, "same") == nil {
				wins.Add(1)
			}
		})
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("%d containers were renamed to the same name", wins.Load())
	}
	all, _ := List()
	n := 0
	for _, c := range all {
		if c.Name == "same" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d containers are named same", n)
	}
}
