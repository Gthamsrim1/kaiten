// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/build"
	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/progress"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

type pruneMode struct{ force, dry *bool }

func (c *command) pruneFlags() pruneMode {
	return pruneMode{c.bool("f,force", "do not ask for confirmation"), c.bool("dry-run", "show what would be removed and remove nothing")}
}

func (c *command) parsePrune(args []string) {
	if rest := c.parse(args); len(rest) > 0 {
		fatalf("%s takes no arguments, got %q", c.Name(), rest[0])
	}
}

func systemPrune(args []string) {
	cmd := newCommand("system prune", "[OPTIONS]")
	all := cmd.bool("a,all", "also remove every image without containers, not just untagged ones")
	p := newPruning(cmd.pruneFlags())
	cmd.parsePrune(args)
	p.addContainers()
	p.addCache(0)
	p.addImages(*all)
	p.run()
}

func containerPrune(args []string) {
	cmd := newCommand("container prune", "[OPTIONS]")
	p := newPruning(cmd.pruneFlags())
	cmd.parsePrune(args)
	p.addContainers()
	p.run()
}

func (p *pruning) rows() [][]string {
	var rows [][]string
	for _, c := range p.containers {
		note := state(c)
		if p.imageGoes(c) {
			note += dimmed(" · its image goes too, so undo cannot bring it back")
		}
		rows = append(rows, []string{accent("container"), c.Name, note})
	}
	if e, i := len(p.stale.Entries), len(p.stale.Images); e+i > 0 {
		rows = append(rows, []string{accent("build cache"), fmt.Sprintf("%d %s, %d intermediate %s", e, plural(e, "step", "steps"), i, plural(i, "image", "images")), ""})
	}
	tags := loadTagIndex()
	intermediate := 0
	for _, img := range p.images {
		if img.Intermediate {
			intermediate++
			continue
		}
		name := strings.Join(tags[img.ID], ", ")
		if name == "" {
			name = "untagged " + image.ShortID(img.ID)
		}
		rows = append(rows, []string{accent("image"), name, dimmed(progress.Human(img.Size) + " unpacked")})
	}
	if intermediate > 0 {
		rows = append(rows, []string{accent("build cache"), fmt.Sprintf("%d intermediate %s", intermediate, plural(intermediate, "image", "images")), ""})
	}
	for _, v := range p.volumes {
		rows = append(rows, []string{accent("volume"), v, dimmed(owner(v))})
	}
	for _, n := range p.networks {
		rows = append(rows, []string{accent("network"), n, ""})
	}
	return rows
}

func (p *pruning) run() {
	rows := p.rows()
	if *p.mode.dry || (!*p.mode.force && len(rows) > 0) {
		if len(rows) == 0 {
			fmt.Println(dimmed("  nothing to remove"))
			return
		}
		fmt.Println("This removes:")
		table("  ", rows)
		if len(rows) > len(p.networks) {
			now, later := p.frees()
			fmt.Print("and frees about ", progress.Human(now))
			if later > 0 {
				fmt.Printf(" now and %s after 24 hours; until then kaiten undo can bring that part back", progress.Human(later))
			}
			fmt.Println()
		}
		if *p.mode.dry {
			return
		}
		confirm("Remove them?")
	}
	p.remove()
	if len(rows) == 0 {
		fmt.Println(dimmed("  nothing to remove"))
	}
}

func confirm(question string) {
	fmt.Print(question, " [y/N] ")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return
	case "":
		if err != nil {
			fmt.Println()
			fatalf("nothing was removed: there is nobody to ask, pass -f to remove without asking")
		}
	}
	fatalf("nothing was removed")
}

func (p *pruning) remove() {
	defer undoHint()
	for _, c := range p.containers {
		gone := p.imageGoes(c)
		if c, err := container.Load(c.ID); err == nil && stopped(c) && (gone && deleteContainer(c) == nil || !gone && removeContainer(c, false) == nil) {
			fmt.Println(dimmed("○"), "removed container", c.Name)
		}
	}
	if p.cache != nil {
		res, err := build.PruneCache(*p.cache, func(id string) bool { return len(containersUsing(id)) > 0 })
		if err != nil {
			fatal(err)
		}
		if res.Entries+res.Images > 0 {
			fmt.Printf("%s removed %d cached steps and %d intermediate images\n", dimmed("○"), res.Entries, res.Images)
		}
	}
	for _, img := range p.images {
		removeImage(img.ID, true)
	}
	for _, v := range p.volumes {
		if len(volumeUsers(v)) == 0 {
			removeVolume(v)
		}
	}
	for _, n := range p.networks {
		if runtime.RemoveNetwork(n) == nil {
			fmt.Println(dimmed("○"), "removed network", n)
		}
	}
	if p.store {
		reclaim()
	}
}
