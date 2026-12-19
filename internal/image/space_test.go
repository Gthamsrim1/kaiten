// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package image

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/layer"
)

func TestSpaceMatchesWhatIsFreed(t *testing.T) {
	setup(t)
	base := files(t, map[string]string{"lib": random(1), "shared": random(2)})
	a, err := NewLocal(nil, [][]layer.Entry{base, files(t, map[string]string{"a": random(3)})}, Config{Cmd: []string{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NewLocal(nil, [][]layer.Entry{base, files(t, map[string]string{"b": random(4), "copy": random(2)})}, Config{Cmd: []string{"b"}})
	RememberDiffID("sha256:"+digest([]byte("x"))[7:], a.Layers[1])
	st, _ := Objects()
	st.Put([]byte(random(5)))

	s, err := Measure()
	if err != nil {
		t.Fatal(err)
	}
	onDisk := func() (n int64) {
		for _, dir := range []string{"objects", "layers", "images"} {
			n += treeSize(t, home.Path(dir))
		}
		return n
	}
	before := onDisk()
	if s.Total != before {
		t.Errorf("total %d, files take %d", s.Total, before)
	}
	only := s.Exclusive([]*Image{a, b})
	if all := s.Of([]*Image{a, b}); all >= s.Total || s.Of([]*Image{a})+only[1] != all || s.Of([]*Image{b})+only[0] != all {
		t.Errorf("a %d (only %d), b %d (only %d), both %d, total %d", s.Of([]*Image{a}), only[0], s.Of([]*Image{b}), only[1], all, s.Total)
	}
	want := s.Total - s.Of([]*Image{b})
	if err := Remove(a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := GC(); err != nil {
		t.Fatal(err)
	}
	if freed := before - onDisk(); freed != want {
		t.Errorf("predicted %d bytes, removing the image freed %d", want, freed)
	}
}

func TestSpaceCountsHardLinkedLayersOnce(t *testing.T) {
	setup(t)
	img, _ := NewLocal(nil, [][]layer.Entry{files(t, map[string]string{"f": random(6)})}, Config{})
	before, _ := Measure()
	if err := os.Link(LayerPath(img.Layers[0]), LayerPath("sha256:"+digest([]byte("link"))[7:])); err != nil {
		t.Skip(err)
	}
	if after, _ := Measure(); after.Total != before.Total {
		t.Errorf("a hard link grew the total from %d to %d", before.Total, after.Total)
	}
}

func random(seed uint64) string {
	r, b := rand.New(rand.NewPCG(seed, 1)), make([]byte, 100<<10)
	for i := range b {
		b[i] = byte(r.Uint32())
	}
	return string(b)
}

func treeSize(t *testing.T, dir string) (n int64) {
	t.Helper()
	filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			info, _ := d.Info()
			n += info.Size()
		}
		return nil
	})
	return n
}
