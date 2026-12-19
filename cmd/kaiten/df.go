// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/progress"
	"github.com/Gthamsrim1/kaiten/internal/snapshot"
)

func (d *diskUse) imageRow() (row []string, disk, unused int64) {
	var unpacked int64
	for _, img := range d.images {
		unpacked += img.Size
	}
	disk = d.space.Of(d.images)
	unused = disk - d.space.Of(d.inUse(d.images))
	return dfRow("images", fmt.Sprint(len(d.images)), disk, unused, progress.Human(unpacked)+" unpacked"), disk, unused
}

func dfRow(kind, count string, size, unused int64, note string) []string {
	free := dimmed("–")
	if unused > 0 {
		free = progress.Human(unused)
	}
	return []string{accent(kind), count, progress.Human(size), free, dimmed(note)}
}

func dfHeader(cols ...string) []string {
	for i := range cols {
		cols[i] = dimmed(cols[i])
	}
	return cols
}

func systemDF(args []string) {
	cmd := newCommand("system df", "[OPTIONS]")
	verbose := cmd.bool("v,verbose", "list every image, container and volume")
	cmd.parse(args)
	d := measureDisk()

	images, total, free := d.imageRow()
	rows := [][]string{dfHeader("", "", "on disk", "unused", ""), images}
	add := func(kind, count string, size, unused int64, note string) {
		rows = append(rows, dfRow(kind, count, size, unused, note))
		total, free = total+size, free+unused
	}

	var files, logs, idleFiles, idleLogs int64
	for _, c := range d.containers {
		files, logs = files+c.files, logs+c.logs
		if stopped(c.Container) {
			idleFiles, idleLogs = idleFiles+c.files, idleLogs+c.logs
		}
	}
	add("containers", fmt.Sprint(len(d.containers)), files, idleFiles, "files written by containers")
	add("logs", "", logs, idleLogs, "")

	var data, idleData, mounts, idleMounts int64
	plain := 0
	for _, v := range d.volumes {
		idle := v.size
		if len(v.users) > 0 {
			idle = 0
		}
		if v.cache {
			mounts, idleMounts = mounts+v.size, idleMounts+idle
			continue
		}
		plain++
		data, idleData = data+v.size, idleData+idle
	}
	add("volumes", fmt.Sprint(plain), data, idleData, "")

	all := d.space.Of(d.space.Images)
	cache := all - d.space.Of(d.images)
	held := d.space.Of(append(d.inUse(d.space.Images), d.images...)) - d.space.Of(d.images)
	note := ""
	if mounts > 0 {
		note = progress.Human(mounts) + " in cache mounts"
	}
	add("build cache", fmt.Sprint(d.steps), cache+mounts, cache-held+idleMounts, note)
	if d.snapshots > 0 {
		add("snapshots", fmt.Sprint(len(snapshot.List())), d.snapshots, 0, "kaiten volume snapshots lists them")
	}
	if d.removed > 0 {
		add("removed", "", d.removed, d.removed, "kept 24 hours for kaiten undo · undo --empty frees it now")
	}
	if left := d.space.Total - all; left > 0 {
		add("leftovers", "", left, left, "unfinished downloads and data nothing refers to")
	}
	rows = append(rows, dfRow("total", "", total, free, ""))

	fmt.Println()
	table("  ", rows)
	if *verbose {
		d.imageTable()
		d.containerTable()
		d.volumeTable()
	}
	fmt.Println()
	fmt.Println(dimmed("  kaiten system prune --dry-run shows what can go · add -a for images without containers"))
	if idleMounts > 0 {
		fmt.Println(dimmed("  kaiten builder prune -a also clears cache mounts"))
	}
	if !*verbose {
		fmt.Println(dimmed("  kaiten system df -v lists every image, container and volume"))
	}
}

func cmdImagesDF(args []string) {
	newCommand("images df", "").parse(args)
	d := &diskUse{users: map[string][]string{}}
	list, err := container.List()
	if err != nil {
		fatal(err)
	}
	for _, c := range list {
		d.users[c.Config.ImageID] = append(d.users[c.Config.ImageID], c.Name)
	}
	d.measureImages()
	d.imageTable()
	_, disk, unused := d.imageRow()
	fmt.Println()
	fmt.Println(dimmed(fmt.Sprintf("  %d %s · %s on disk · %s used by no container", len(d.images), plural(len(d.images), "image", "images"), progress.Human(disk), progress.Human(unused))))
}

func (d *diskUse) imageTable() {
	if len(d.images) == 0 {
		return
	}
	tags := loadTagIndex()
	rows := [][]string{dfHeader("image", "id", "unpacked", "on disk", "only here", "used by")}
	for i, only := range d.space.Exclusive(d.images) {
		img := d.images[i]
		name := strings.Join(tags[img.ID], ", ")
		if name == "" {
			name = dimmed("untagged")
		}
		rows = append(rows, []string{name, dimmed(image.ShortID(img.ID)[:8]), progress.Human(img.Size),
			progress.Human(d.space.Of([]*image.Image{img})), progress.Human(only), usedBy(d.users[img.ID])})
	}
	fmt.Println()
	table("  ", rows)
}

func (d *diskUse) containerTable() {
	if len(d.containers) == 0 {
		return
	}
	rows := [][]string{dfHeader("container", "files", "logs", "status")}
	for _, c := range d.containers {
		rows = append(rows, []string{c.Name, progress.Human(c.files), progress.Human(c.logs), state(c.Container)})
	}
	fmt.Println()
	table("  ", rows)
}

func (d *diskUse) volumeTable() {
	if len(d.volumes) == 0 {
		return
	}
	rows := [][]string{dfHeader("volume", "size", "used by", "belongs to")}
	for _, v := range d.volumes {
		rows = append(rows, []string{v.name, progress.Human(v.size), usedBy(v.users), dimmed(owner(v.name))})
	}
	fmt.Println()
	table("  ", rows)
}

func usedBy(names []string) string {
	if len(names) == 0 {
		return dimmed("nothing")
	}
	return strings.Join(names, ", ")
}
