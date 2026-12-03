// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
)

func intermediate(t *testing.T, name string) *image.Image {
	t.Helper()
	img, err := image.NewLocal(nil, [][]layer.Entry{{{Path: name}}}, image.Config{})
	if err != nil {
		t.Fatal(err)
	}
	img.Intermediate = true
	if err := image.Save(img); err != nil {
		t.Fatal(err)
	}
	return img
}

func TestPruneCacheKeepsRecentEntries(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	old, recent, used := intermediate(t, "old"), intermediate(t, "recent"), intermediate(t, "used")
	oldKey, recentKey := strings.Repeat("a", 64), strings.Repeat("b", 64)
	cachePut(oldKey, old.ID)
	cachePut(recentKey, recent.ID)
	past := time.Now().Add(-48 * time.Hour)
	os.Chtimes(cacheFile(oldKey), past, past)

	res, err := PruneCache(24*time.Hour, func(id string) bool { return id == used.ID })
	if err != nil {
		t.Fatal(err)
	}
	if res.Entries != 1 {
		t.Errorf("removed %d entries, want 1", res.Entries)
	}
	if _, err := cacheGet(recentKey); err != nil {
		t.Error("recent entry was pruned")
	}
	if _, err := cacheGet(oldKey); err == nil {
		t.Error("old entry survived")
	}

	if _, err := PruneCache(0, func(id string) bool { return id == used.ID }); err != nil {
		t.Fatal(err)
	}
	for _, img := range []*image.Image{old, recent} {
		if _, err := image.Get(img.ID); err == nil {
			t.Errorf("intermediate %s survived a full prune", image.ShortID(img.ID))
		}
	}
	if _, err := image.Get(used.ID); err != nil {
		t.Error("an intermediate image used by a container was pruned")
	}
}
