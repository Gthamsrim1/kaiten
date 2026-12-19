// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package image

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/Gthamsrim1/kaiten/internal/home"
)

type Space struct {
	Images []*Image
	Total  int64
	sizes  []int64
	chunks map[[32]byte]int
	files  map[string]int
	layers map[string][]int
}

func Measure() (*Space, error) {
	st, err := Objects()
	if err != nil {
		return nil, err
	}
	unlock, err := home.RLock("store")
	if err != nil {
		return nil, err
	}
	defer unlock()
	s := &Space{chunks: map[[32]byte]int{}, files: map[string]int{}, layers: map[string][]int{}}
	if s.Images, err = List(); err != nil {
		return nil, err
	}
	if err := st.Walk(func(h [32]byte, size int64) error {
		s.chunks[h] = s.add(size)
		return nil
	}); err != nil {
		return nil, err
	}
	indexes := s.addFiles()
	for _, img := range s.Images {
		for _, d := range img.Layers {
			if s.layers[d] != nil {
				continue
			}
			if s.layers[d], err = s.layerItems(d, indexes[hexOf(d)]); err != nil {
				return nil, err
			}
		}
	}
	return s, nil
}

func (s *Space) add(size int64) int {
	s.sizes = append(s.sizes, size)
	s.Total += size
	return len(s.sizes) - 1
}

func (s *Space) addFiles() map[string][]string {
	indexes, linked := map[string][]string{}, map[uint64]int{}
	for _, pattern := range []string{"images/*", "layers/*", "layers/blobs/*", "layers/by-diff/*", "lazy/files/*"} {
		paths, _ := filepath.Glob(home.Path(pattern))
		for _, p := range paths {
			info, err := os.Stat(p)
			if err != nil || info.IsDir() {
				continue
			}
			sys := info.Sys().(*syscall.Stat_t)
			item, ok := linked[sys.Ino]
			if !ok {
				item = s.add(min(info.Size(), sys.Blocks*512))
				linked[sys.Ino] = item
			}
			s.files[p] = item
			switch filepath.Base(filepath.Dir(p)) {
			case "blobs":
				indexes[filepath.Base(p)] = append(indexes[filepath.Base(p)], p)
			case "by-diff":
				data, _ := os.ReadFile(p)
				digest := strings.TrimPrefix(string(data), "sha256:")
				indexes[digest] = append(indexes[digest], p)
			}
		}
	}
	return indexes
}

func (s *Space) layerItems(digest string, files []string) ([]int, error) {
	entries, err := loadLayer(digest)
	if err != nil {
		return nil, err
	}
	items := []int{}
	for _, e := range entries {
		for _, c := range e.Chunks {
			if item, ok := s.chunks[c.Hash]; ok {
				items = append(items, item)
			}
		}
		if e.Remote != nil {
			files = append(files, StagingPath(e.Remote.Digest))
		}
	}
	for _, p := range append(files, LayerPath(digest), PartialPath(digest), pendingPath(digest)) {
		if item, ok := s.files[p]; ok {
			items = append(items, item)
		}
	}
	return items, nil
}

func (s *Space) items(img *Image, visit func(item int)) {
	if item, ok := s.files[home.Path("images", hexOf(img.ID)+".json")]; ok {
		visit(item)
	}
	for _, d := range img.Layers {
		for _, item := range s.layers[d] {
			visit(item)
		}
	}
}

func (s *Space) Of(images []*Image) int64 {
	var n int64
	seen := make([]bool, len(s.sizes))
	for _, img := range images {
		s.items(img, func(item int) {
			if !seen[item] {
				seen[item] = true
				n += s.sizes[item]
			}
		})
	}
	return n
}

func (s *Space) Exclusive(images []*Image) []int64 {
	owner := make([]int, len(s.sizes))
	for i, img := range images {
		s.items(img, func(item int) {
			if owner[item] == 0 {
				owner[item] = i + 1
			} else if owner[item] != i+1 {
				owner[item] = -1
			}
		})
	}
	out := make([]int64, len(images))
	for item, o := range owner {
		if o > 0 {
			out[o-1] += s.sizes[item]
		}
	}
	return out
}
