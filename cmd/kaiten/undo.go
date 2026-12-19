// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/progress"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
	"github.com/Gthamsrim1/kaiten/internal/trash"
)

func cmdUndo(args []string) {
	cmd := newCommand("undo", "[OPTIONS] [ID|CONTAINER|VOLUME...]")
	show := cmd.bool("l,list", "list what can be brought back")
	empty := cmd.bool("empty", "delete everything kept for undo, for good")
	force := cmd.bool("f,force", "do not ask for confirmation with --empty")
	names := cmd.parse(args)
	batches := trash.List()
	if len(batches) == 0 {
		fmt.Println(dimmed("  nothing to undo · removed containers and volumes are kept for 24 hours"))
		return
	}
	if *show || *empty {
		undoList(batches)
		if *empty {
			if !*force {
				confirm("Delete them for good?")
			}
			if err := runtime.Remove(trash.Dir()); err != nil {
				fatal(err)
			}
		}
		return
	}
	items := batches[0].Items
	if len(names) > 0 {
		items = nil
		for _, n := range names {
			found := undoFind(batches, n)
			if len(found) == 0 {
				fatalf("nothing named %s was removed in the last 24 hours (kaiten undo --list)", n)
			}
			items = append(items, found...)
		}
	}
	failed := false
	var containers []string
	for _, it := range items {
		if err := trash.Restore(it); err != nil {
			fmt.Fprintln(os.Stderr, "kaiten:", err)
			failed = true
			continue
		}
		fmt.Println(good("●"), "restored", it.Kind, it.Name)
		if it.Kind == "container" {
			containers = append(containers, it.Name)
		}
	}
	if len(containers) > 0 {
		fmt.Println(dimmed("  start with: kaiten start " + strings.Join(containers, " ")))
	}
	if failed {
		os.Exit(1)
	}
}

func undoFind(batches []trash.Batch, name string) []trash.Item {
	for _, b := range batches {
		if b.ID == name {
			return b.Items
		}
	}
	for _, b := range batches {
		for _, it := range b.Items {
			if it.Name == name || (it.Container != nil && len(name) >= 4 && strings.HasPrefix(it.Container.ID, name)) {
				return []trash.Item{it}
			}
		}
	}
	return nil
}

func undoList(batches []trash.Batch) {
	var dirs []string
	for _, b := range batches {
		dirs = append(dirs, filepath.Join(trash.Dir(), b.ID))
	}
	sizes := runtime.TreeSizes(dirs)
	rows := [][]string{dfHeader("id", "removed", "by", "size", "contents")}
	for i, b := range batches {
		var names []string
		for _, it := range b.Items {
			names = append(names, it.Kind+" "+it.Name)
		}
		rows = append(rows, []string{b.ID, ago(b.At) + " ago", dimmed("kaiten " + b.Command), progress.Human(sizes[i]), strings.Join(names, ", ")})
	}
	fmt.Println()
	table("  ", rows)
	fmt.Println()
}

func undoHint() {
	if trash.Used() && isTerminal(os.Stderr) {
		fmt.Fprintln(os.Stderr, dimmed("  kaiten undo brings these back within 24 hours"))
	}
}
