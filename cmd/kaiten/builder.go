// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/build"
	"github.com/Gthamsrim1/kaiten/internal/container"
)

func cmdBuilder(args []string) {
	if len(args) == 0 || args[0] != "prune" {
		fatalf("usage: kaiten builder prune [-a] [--keep-duration 24h]")
	}
	cmd := newCommand("builder prune", "[OPTIONS]")
	all := cmd.bool("a,all", "also remove cache directories mounted by run steps (cache: and RUN --mount=type=cache)")
	keep := cmd.string("keep-duration", "", "keep cache used within this long (e.g. 24h)")
	cmd.parse(args[1:])
	var d time.Duration
	if *keep != "" {
		var err error
		if d, err = time.ParseDuration(*keep); err != nil || d < 0 {
			fatalf("invalid --keep-duration %q", *keep)
		}
	}
	pruneBuildCache(d, *all)
	reclaim()
}

func pruneBuildCache(keep time.Duration, mounts bool) {
	res, err := build.PruneCache(keep, func(id string) bool { return len(containersUsing(id)) > 0 })
	if err != nil {
		fatal(err)
	}
	if res.Entries+res.Images > 0 {
		fmt.Printf("%s removed %d cached steps and %d intermediate images\n", dimmed("○"), res.Entries, res.Images)
	}
	if mounts {
		for _, n := range volumes() {
			if v, err := container.ReadVolume(n); err == nil && v.Labels[container.LabelCache] != "" && len(volumeUsers(n)) == 0 {
				removeVolume(n)
			}
		}
	}
}
