// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"time"
)

func cmdBuilder(args []string) {
	if len(args) == 0 || args[0] != "prune" {
		fatalf("usage: kaiten builder prune [-a] [--keep-duration 24h]")
	}
	cmd := newCommand("builder prune", "[OPTIONS]")
	all := cmd.bool("a,all", "also remove cache directories mounted by run steps (cache: and RUN --mount=type=cache)")
	keep := cmd.string("keep-duration", "", "keep cache used within this long (e.g. 24h)")
	mode := cmd.pruneFlags()
	cmd.parsePrune(args[1:])
	var d time.Duration
	if *keep != "" {
		var err error
		if d, err = time.ParseDuration(*keep); err != nil || d < 0 {
			fatalf("invalid --keep-duration %q", *keep)
		}
	}
	p := newPruning(mode)
	p.addCache(d)
	if *all {
		for _, n := range volumes() {
			if isCacheMount(n) {
				p.addVolume(n)
			}
		}
	}
	p.run()
}
