// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"path/filepath"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
	"github.com/Gthamsrim1/kaiten/internal/snapshot"
	"github.com/Gthamsrim1/kaiten/internal/trash"
)

type containerUse struct {
	*container.Container
	files, logs int64
}

type volumeUse struct {
	name  string
	size  int64
	users []string
	cache bool
}

type diskUse struct {
	space      *image.Space
	images     []*image.Image
	users      map[string][]string
	containers []containerUse
	volumes    []volumeUse
	steps      int
	removed    int64
	snapshots  int64
}

func measureDisk() *diskUse {
	d := &diskUse{users: map[string][]string{}}
	list, err := container.List()
	if err != nil {
		fatal(err)
	}
	mounted := map[string][]string{}
	var dirs []string
	for _, c := range list {
		d.users[c.Config.ImageID] = append(d.users[c.Config.ImageID], c.Name)
		for _, m := range c.Config.Mounts {
			if m.Type == "volume" {
				mounted[m.Source] = append(mounted[m.Source], c.Name)
			}
		}
		dirs = append(dirs, container.Dir(c.ID))
	}
	names := volumes()
	for _, n := range names {
		dirs = append(dirs, home.Path("volumes", n))
	}
	sizes := runtime.TreeSizes(append(dirs, trash.Dir(), snapshot.Dir()))
	d.removed, d.snapshots = sizes[len(dirs)], sizes[len(dirs)+1]
	for i, c := range list {
		var logs int64
		paths, _ := filepath.Glob(container.Dir(c.ID, "container.log*"))
		for _, p := range paths {
			if info, err := os.Stat(p); err == nil {
				logs += info.Size()
			}
		}
		d.containers = append(d.containers, containerUse{c, max(sizes[i]-logs, 0), logs})
	}
	for i, n := range names {
		v, err := container.ReadVolume(n)
		d.volumes = append(d.volumes, volumeUse{n, sizes[len(list)+i], mounted[n], err == nil && v.Labels[container.LabelCache] != ""})
	}
	steps, _ := filepath.Glob(home.Path("buildcache", "*", "*"))
	d.steps = len(steps)
	d.measureImages()
	return d
}

func (d *diskUse) measureImages() {
	var err error
	if d.space, err = image.Measure(); err != nil {
		fatal(err)
	}
	for _, img := range d.space.Images {
		if !img.Intermediate {
			d.images = append(d.images, img)
		}
	}
}

func (d *diskUse) inUse(images []*image.Image) (used []*image.Image) {
	for _, img := range images {
		if len(d.users[img.ID]) > 0 {
			used = append(used, img)
		}
	}
	return used
}
