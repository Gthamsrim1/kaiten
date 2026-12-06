// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package fsck

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
)

func setup(t *testing.T) *image.Image {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	src := t.TempDir()
	data := make([]byte, 200<<10)
	rand.Read(data)
	os.WriteFile(filepath.Join(src, "f"), data, 0o644)

	st, err := image.Objects()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := layer.FromDir(src, st)
	if err != nil {
		t.Fatal(err)
	}
	img, err := image.NewLocal(nil, [][]layer.Entry{entries}, image.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := image.Tag("app:1", img.ID); err != nil {
		t.Fatal(err)
	}
	return img
}

func TestHealthyStore(t *testing.T) {
	setup(t)
	res, err := Run(false)
	if err != nil || !res.OK() || res.Chunks == 0 {
		t.Fatalf("Run = %+v, %v", res, err)
	}
}

func TestDamagedChunkIsRepaired(t *testing.T) {
	img := setup(t)
	var victim string
	filepath.WalkDir(home.Path("objects"), func(p string, d os.DirEntry, _ error) error {
		if !d.IsDir() {
			victim = p
		}
		return nil
	})
	os.Truncate(victim, 10)

	res, err := Run(false)
	if err != nil {
		t.Fatal(err)
	}
	if res.BadChunks != 1 || len(res.BadLayers) != 1 || len(res.BadImages) != 1 || res.BadImages[0] != img.ID {
		t.Fatalf("Run(false) = %+v", res)
	}
	if _, err := image.Get("app:1"); err != nil {
		t.Fatal("check without --repair changed the store")
	}

	if res, err = Run(true); err != nil || res.BadImages[0] != img.ID || len(res.BadTags) != 1 {
		t.Fatalf("Run(true) = %+v, %v", res, err)
	}
	if res, err = Run(false); err != nil || !res.OK() {
		t.Fatalf("after repair: %+v, %v", res, err)
	}
	if _, err := image.Get("app:1"); err == nil {
		t.Fatal("damaged image is still tagged")
	}
}

func TestUnreadableMetadata(t *testing.T) {
	setup(t)
	os.WriteFile(home.Path("tags.json"), nil, 0o644)
	paths, _ := filepath.Glob(home.Path("layers", "*.layer"))
	os.WriteFile(paths[0], []byte("x"), 0o644)

	res, err := Run(true)
	if err != nil || len(res.BadLayers) != 1 || len(res.BadImages) != 1 || res.BadTags[0] != "tags.json" {
		t.Fatalf("Run(true) = %+v, %v", res, err)
	}
	if res, err = Run(false); err != nil || !res.OK() {
		t.Fatalf("after repair: %+v, %v", res, err)
	}
}

func TestSampleChecksAFraction(t *testing.T) {
	setup(t)
	full, err := Run(false)
	if err != nil || full.Chunks != full.Total {
		t.Fatalf("full run = %+v, %v", full, err)
	}
	res, err := Sample(false, 0.000001)
	if err != nil || res.Total != full.Total || res.Chunks >= res.Total || !res.OK() {
		t.Fatalf("sample = %+v, %v", res, err)
	}
}

func TestPartialImageIsNotDamaged(t *testing.T) {
	img := setup(t)
	d := img.Layers[0]
	entries, err := layer.Load(image.LayerPath(d))
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(image.LayerPath(d))
	if err := image.SavePartial(d, entries, image.Pending{Source: "localhost:5000/app"}); err != nil {
		t.Fatal(err)
	}
	res, err := Run(true)
	if err != nil || !res.OK() || !image.IsPartial(d) {
		t.Fatalf("Run(true) on an image still being pulled = %+v, %v", res, err)
	}
}
