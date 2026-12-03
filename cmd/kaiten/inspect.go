// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/Gthamsrim1/kaiten/internal/compat"
	"github.com/Gthamsrim1/kaiten/internal/container"
)

func cmdInspect(args []string) {
	cmd := newCommand("inspect", "[OPTIONS] NAME|ID...")
	format := cmd.string("f,format", "", "format the output with a Go template")
	kind := cmd.string("type", "", "only container or image")
	names := cmd.parse(args)
	if len(names) == 0 {
		cmd.Usage()
		os.Exit(1)
	}
	var out []any
	failed := false
	for _, n := range names {
		if *kind != "image" {
			if c, err := container.Find(n); err == nil {
				out = append(out, compat.Container(c))
				continue
			}
		}
		if *kind != "container" {
			if img, err := imageGet(n); err == nil {
				out = append(out, compat.Image(img))
				continue
			}
		}
		fmt.Fprintf(os.Stderr, "kaiten: no such object: %s\n", n)
		failed = true
	}
	if *format != "" {
		printFormatted(*format, out, nil)
	} else {
		if out == nil {
			out = []any{}
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "    ")
		enc.Encode(out)
	}
	if failed {
		os.Exit(1)
	}
}
