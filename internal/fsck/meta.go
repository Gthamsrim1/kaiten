// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package fsck

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
)

func checkImages(badLayer map[string]bool, repair bool) []string {
	var out []string
	paths, _ := filepath.Glob(home.Path("images", "*.json"))
	for _, p := range paths {
		id := "sha256:" + strings.TrimSuffix(filepath.Base(p), ".json")
		if imageOK(p, badLayer) {
			continue
		}
		out = append(out, id)
		if repair {
			image.Remove(id)
		}
	}
	return out
}

func imageOK(path string, badLayer map[string]bool) bool {
	var img image.Image
	if err := home.ReadJSON(path, &img); err != nil {
		return false
	}
	for _, d := range img.Layers {
		if badLayer[strings.TrimPrefix(d, "sha256:")] || !image.HasLayer(d) && !image.IsPartial(d) {
			return false
		}
	}
	return true
}

func checkTags(repair bool) ([]string, error) {
	tags, err := image.Tags()
	if err != nil {
		if repair {
			return []string{"tags.json"}, home.WriteJSON(home.Path("tags.json"), map[string]string{})
		}
		return []string{"tags.json"}, nil
	}
	var out []string
	for name, id := range tags {
		p := home.Path("images", strings.TrimPrefix(id, "sha256:")+".json")
		if _, err := os.Stat(p); err == nil {
			continue
		}
		out = append(out, name)
		if repair {
			if _, err := image.Untag(name); err != nil {
				return out, err
			}
		}
	}
	return out, nil
}
