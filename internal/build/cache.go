// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
)

func cacheFile(key string) string { return home.Path("buildcache", key[:2], key) }

func legacyCachePath() string { return home.Path("buildcache.json") }

func cacheGet(key string) (*image.Image, error) {
	data, err := os.ReadFile(cacheFile(key))
	if err != nil {
		legacy := map[string]string{}
		if home.ReadJSON(legacyCachePath(), &legacy) != nil || legacy[key] == "" {
			return nil, image.ErrNotFound
		}
		data = []byte(legacy[key])
	}
	img, err := image.Get(strings.TrimSpace(string(data)))
	if err == nil {
		now := time.Now()
		os.Chtimes(cacheFile(key), now, now)
	}
	return img, err
}

func cachePut(key, id string) error {
	if err := os.MkdirAll(filepath.Dir(cacheFile(key)), 0o755); err != nil {
		return err
	}
	return home.WriteFile(cacheFile(key), []byte(id), 0o644)
}

type PruneResult struct {
	Entries, Images int
}

func PruneCache(keep time.Duration, inUse func(id string) bool) (PruneResult, error) {
	var res PruneResult
	unlock, err := home.Lock("store")
	if err != nil {
		return res, err
	}
	defer unlock()

	cutoff := time.Now().Add(-keep)
	kept := map[string]bool{}
	paths, _ := filepath.Glob(home.Path("buildcache", "*", "*"))
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		if keep > 0 && info.ModTime().After(cutoff) {
			if id, err := os.ReadFile(p); err == nil {
				kept[strings.TrimSpace(string(id))] = true
			}
			continue
		}
		if os.Remove(p) == nil {
			res.Entries++
		}
	}
	if keep == 0 {
		os.Remove(legacyCachePath())
	}
	imgs, err := image.List()
	if err != nil {
		return res, err
	}
	for _, img := range imgs {
		if !img.Intermediate || kept[img.ID] || inUse(img.ID) {
			continue
		}
		if keep > 0 && img.Created.After(cutoff) {
			continue
		}
		if image.Remove(img.ID) == nil {
			res.Images++
		}
	}
	return res, nil
}
