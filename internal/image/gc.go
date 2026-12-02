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
	"github.com/Gthamsrim1/kaiten/internal/layer"
)

type GCResult struct {
	Layers, Chunks int
	Freed          int64
}

func GC() (GCResult, error) {
	var res GCResult
	unlock, err := home.Lock("store")
	if err != nil {
		return res, err
	}
	defer unlock()

	images, err := List()
	if err != nil {
		return res, err
	}
	usedLayers := map[string]bool{}
	for _, img := range images {
		for _, d := range img.Layers {
			usedLayers[hexOf(d)+".layer"] = true
		}
	}

	paths, _ := filepath.Glob(home.Path("layers", "*.layer"))

	usedInodes := map[uint64]bool{}
	for _, p := range paths {
		if usedLayers[filepath.Base(p)] {
			usedInodes[inode(p)] = true
		}
	}

	used := map[[32]byte]bool{}
	for _, p := range paths {
		name := filepath.Base(p)
		if !usedLayers[name] && usedInodes[inode(p)] {
			continue
		}
		if !usedLayers[name] {
			if info, err := os.Stat(p); err == nil {
				res.Freed += info.Size()
			}
			os.Remove(p)
			res.Layers++
			continue
		}
		entries, err := layer.Load(p)
		if err != nil {
			return res, err
		}
		for _, e := range entries {
			for _, c := range e.Chunks {
				used[c.Hash] = true
			}
		}
	}

	st, err := Objects()
	if err != nil {
		return res, err
	}
	_, freed := st.RemoveTemp()
	res.Freed += freed
	err = st.Walk(func(h [32]byte, size int64) error {
		if !used[h] {
			res.Chunks++
			res.Freed += size
			return st.Remove(h)
		}
		return nil
	})
	return res, err
}

func inode(p string) uint64 {
	info, err := os.Stat(p)
	if err != nil {
		return 0
	}
	return info.Sys().(*syscall.Stat_t).Ino
}

func Usage() (logical, onDisk int64, err error) {
	images, err := List()
	if err != nil {
		return 0, 0, err
	}
	for _, img := range images {
		if !img.Intermediate {
			logical += img.Size
		}
	}
	for _, dir := range []string{"objects", "layers", "images"} {
		filepath.Walk(home.Path(dir), func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() && !strings.HasSuffix(p, ".tmp") {
				onDisk += info.Size()
			}
			return nil
		})
	}
	return logical, onDisk, nil
}
