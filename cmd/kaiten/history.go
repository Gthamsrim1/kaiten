// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/progress"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

func cmdHistory(args []string) {
	cmd := newCommand("history", "[OPTIONS] IMAGE")
	full := cmd.bool("no-trunc", "show whole commands")
	names := cmd.parse(args)
	if len(names) != 1 {
		fatalf("history requires exactly 1 image")
	}
	img, err := image.Get(names[0])
	if err != nil {
		fatal(err)
	}
	history := img.LayerHistory()
	next := len(img.Layers)
	rows := [][]string{dfHeader("created", "size", "created by")}
	for i := len(history) - 1; i >= 0; i-- {
		h := history[i]
		size := "0 B"
		if !h.Empty {
			next--
			size = "unknown"
			path := image.LayerPath(img.Layers[next])
			if image.IsPartial(img.Layers[next]) {
				path = image.PartialPath(img.Layers[next])
			}
			if entries, err := layer.Load(path); err == nil {
				size = progress.Human(layer.Size(entries))
			}
		}
		rows = append(rows, []string{built(h.Created), size, createdBy(h, *full)})
	}
	table("  ", rows)
}

func createdBy(h image.History, full bool) string {
	s := strings.Join(strings.Fields(h.CreatedBy), " ")
	s = strings.TrimSuffix(s, " # buildkit")
	if rest, ok := strings.CutPrefix(s, "/bin/sh -c #(nop) "); ok {
		s = strings.TrimSpace(rest)
	} else if rest, ok := strings.CutPrefix(s, "/bin/sh -c "); ok {
		s = "RUN " + rest
	} else if rest, ok := strings.CutPrefix(s, "RUN /bin/sh -c "); ok {
		s = "RUN " + rest
	}
	if s == "" {
		s = h.Comment
	}
	if s == "" {
		return dimmed("not recorded (pull or build the image again to see it)")
	}
	if r := []rune(s); !full && len(r) > 100 {
		s = string(r[:99]) + "…"
	}
	return s
}

func cmdDiff(args []string) {
	names := newCommand("diff", "CONTAINER").parse(args)
	if len(names) != 1 {
		fatalf("diff requires exactly 1 container")
	}
	c, err := container.Find(names[0])
	if err != nil {
		fatal(err)
	}
	if err := runtime.Diff(c); err != nil {
		fatal(err)
	}
}
