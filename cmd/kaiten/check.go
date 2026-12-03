// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/fsck"
	"github.com/Gthamsrim1/kaiten/internal/image"
)

func systemCheck(args []string) {
	cmd := newCommand("system check", "[--repair] [--sample PERCENT]")
	repair := cmd.bool("repair", "remove damaged chunks, layers, images and tags so they can be pulled again")
	sample := cmd.Float64("sample", 100, "verify only this percentage of chunks, chosen at random")
	cmd.parse(args)
	if *sample <= 0 || *sample > 100 {
		fatalf("--sample must be between 0 and 100")
	}

	names := map[string][]string{}
	if tags, err := image.Tags(); err == nil {
		for name, id := range tags {
			names[id] = append(names[id], name)
		}
	}
	res, err := fsck.Sample(*repair, *sample/100)
	if err != nil {
		fatal(err)
	}

	if res.Chunks < res.Total {
		fmt.Printf("%s %d of %d chunks checked (%.4g%% sample)\n", dimmed("○"), res.Chunks, res.Total, *sample)
	} else {
		fmt.Printf("%s %d chunks checked\n", dimmed("○"), res.Chunks)
	}
	if res.OK() {
		fmt.Println(good("●"), "store is healthy")
		return
	}
	verb := "damaged"
	if *repair {
		verb = "removed"
	}
	if res.BadChunks > 0 {
		fmt.Printf("%s %d chunks %s\n", bad("✕"), res.BadChunks, verb)
	}
	for _, l := range res.BadLayers {
		fmt.Printf("%s layer %s %s\n", bad("✕"), image.ShortID(l), verb)
	}
	for _, id := range res.BadImages {
		fmt.Printf("%s image %s %s %s\n", bad("✕"), image.ShortID(id), dimmed(strings.Join(names[id], " ")), verb)
	}
	for _, t := range res.BadTags {
		fmt.Printf("%s tag %s %s\n", bad("✕"), t, verb)
	}
	if !*repair {
		fmt.Println(dimmed("run `kaiten system check --repair`, then pull the affected images again"))
		os.Exit(1)
	}
	fmt.Println(dimmed("pull the affected images again to restore them"))
}
