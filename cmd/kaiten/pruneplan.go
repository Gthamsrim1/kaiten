// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"slices"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/build"
	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
	"github.com/Gthamsrim1/kaiten/internal/trash"
)

type pruning struct {
	mode       pruneMode
	store      bool
	containers []*container.Container
	cache      *time.Duration
	stale      build.Stale
	images     []*image.Image
	volumes    []string
	networks   []string
}

func newPruning(mode pruneMode) *pruning { return &pruning{mode: mode} }

func stopped(c *container.Container) bool {
	return c.State.Status == container.Exited || c.State.Status == container.Created
}

func (p *pruning) addContainers() {
	list, err := container.List()
	if err != nil {
		fatal(err)
	}
	for _, c := range list {
		if stopped(c) {
			p.containers = append(p.containers, c)
		}
	}
}

func (p *pruning) imageUsed() func(id string) bool {
	going, used := map[string]bool{}, map[string]bool{}
	for _, c := range p.containers {
		going[c.ID] = true
	}
	list, err := container.List()
	if err != nil {
		fatal(err)
	}
	for _, c := range list {
		if !going[c.ID] {
			used[c.Config.ImageID] = true
		}
	}
	return func(id string) bool { return used[id] }
}

func (p *pruning) addCache(keep time.Duration) {
	var err error
	if p.stale, err = build.StaleCache(keep, p.imageUsed()); err != nil {
		fatal(err)
	}
	p.cache, p.store = &keep, true
}

func (p *pruning) addImages(all bool) {
	p.store = true
	imgs, err := image.List()
	if err != nil {
		fatal(err)
	}
	used, tags := p.imageUsed(), loadTagIndex()
	cached := map[string]bool{}
	for _, img := range p.stale.Images {
		cached[img.ID] = true
	}
	for _, img := range imgs {
		if !used(img.ID) && !cached[img.ID] && (all || (len(tags[img.ID]) == 0 && !img.Intermediate)) {
			p.images = append(p.images, img)
		}
	}
}

func (p *pruning) addVolume(name string) {
	if len(volumeUsers(name)) == 0 {
		p.volumes = append(p.volumes, name)
	}
}

func (p *pruning) imageGoes(c *container.Container) bool {
	same := func(img *image.Image) bool { return img.ID == c.Config.ImageID }
	return slices.ContainsFunc(p.images, same) || slices.ContainsFunc(p.stale.Images, same)
}

func (p *pruning) frees() (now, later int64) {
	var dirs []string
	var kept []bool
	keeps := trash.Keeps()
	for _, c := range p.containers {
		dirs, kept = append(dirs, container.Dir(c.ID)), append(kept, keeps && !p.imageGoes(c))
	}
	for _, v := range p.volumes {
		dirs, kept = append(dirs, home.Path("volumes", v)), append(kept, keeps && !isCacheMount(v))
	}
	for i, size := range runtime.TreeSizes(dirs) {
		if kept[i] {
			later += size
		} else {
			now += size
		}
	}
	if !p.store {
		return now, later
	}
	space, err := image.Measure()
	if err != nil {
		fatal(err)
	}
	going := slices.Concat(p.images, p.stale.Images)
	var stay []*image.Image
	for _, img := range space.Images {
		if !slices.ContainsFunc(going, func(o *image.Image) bool { return o.ID == img.ID }) {
			stay = append(stay, img)
		}
	}
	return now + space.Total - space.Of(stay), later
}
