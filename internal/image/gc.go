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
	st, err := Objects()
	if err != nil {
		return res, err
	}
	marked, used := map[string]bool{}, map[[32]byte]bool{}
	candidates := map[[32]byte]int64{}
	unlock, err := home.RLock("store")
	if err != nil {
		return res, err
	}
	if _, err = markLayers(marked, used); err == nil {
		err = st.Walk(func(h [32]byte, size int64) error {
			if !used[h] {
				candidates[h] = size
			}
			return nil
		})
	}
	unlock()
	if err != nil {
		return res, err
	}

	if unlock, err = home.Lock("store"); err != nil {
		return res, err
	}
	defer unlock()
	keep, err := markLayers(marked, used)
	if err != nil {
		return res, err
	}
	paths, _ := filepath.Glob(home.Path("layers", "*.layer"))
	partials, _ := filepath.Glob(home.Path("layers", "*.partial"))
	pendings, _ := filepath.Glob(home.Path("layers", "*.pending"))
	paths = append(append(paths, partials...), pendings...)
	for _, p := range paths {
		if !keep(p) {
			if info, err := os.Stat(p); err == nil && os.Remove(p) == nil {
				res.Freed += info.Size()
				res.Layers++
			}
		}
	}
	_, freed := st.RemoveTemp()
	res.Freed += freed + pruneIndexes() + pruneStaging()
	for h := range used {
		delete(candidates, h)
	}
	n, freed := st.Prune(candidates)
	res.Chunks, res.Freed = n, res.Freed+freed
	return res, nil
}

func markLayers(marked map[string]bool, used map[[32]byte]bool) (func(string) bool, error) {
	images, err := List()
	if err != nil {
		return nil, err
	}
	usedLayers := map[string]bool{}
	for _, img := range images {
		for _, d := range img.Layers {
			usedLayers[hexOf(d)+".layer"] = true
			usedLayers[hexOf(d)+".partial"] = true
			usedLayers[hexOf(d)+".pending"] = true
		}
	}
	paths, _ := filepath.Glob(home.Path("layers", "*.layer"))
	partials, _ := filepath.Glob(home.Path("layers", "*.partial"))
	paths = append(paths, partials...)
	usedInodes := map[uint64]bool{}
	for _, p := range paths {
		if usedLayers[filepath.Base(p)] {
			usedInodes[inode(p)] = true
		}
	}
	keep := func(p string) bool { return usedLayers[filepath.Base(p)] || usedInodes[inode(p)] }
	for _, p := range paths {
		name := filepath.Base(p)
		if !usedLayers[name] || marked[name] {
			continue
		}
		entries, err := layer.Load(p)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			for _, c := range e.Chunks {
				used[c.Hash] = true
			}
		}
		marked[name] = true
	}
	return keep, nil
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
	st, err := Objects()
	if err != nil {
		return 0, 0, err
	}
	if onDisk, err = st.Usage(); err != nil {
		return 0, 0, err
	}
	for _, dir := range []string{"layers", "images"} {
		filepath.Walk(home.Path(dir), func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() && !strings.HasSuffix(p, ".tmp") {
				onDisk += info.Size()
			}
			return nil
		})
	}
	return logical, onDisk, nil
}
