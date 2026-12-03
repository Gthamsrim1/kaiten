// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"net"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/progress"
)

func cmdPs(args []string) {
	cmd := newCommand("ps", "[OPTIONS]")
	all := cmd.bool("a,all", "also show stopped containers")
	quiet := cmd.bool("q,quiet", "only print container IDs")
	format := cmd.string("format", "", "Go template, 'table TEMPLATE' or 'json'")
	filterList := cmd.list("f,filter", "filter: name, id, label, status, ancestor, exited")
	last := cmd.int("n,last", -1, "show the n most recently created containers (all states)")
	latest := cmd.bool("l,latest", "show the most recently created container (all states)")
	noTrunc := cmd.bool("no-trunc", "do not truncate IDs")
	cmd.parse(args)
	f := parseFilters(*filterList)
	f.check("name", "id", "label", "status", "ancestor", "exited", "health")
	if *latest {
		*last = 1
	}
	if *last >= 0 || len(f["status"]) > 0 || len(f["exited"]) > 0 {
		*all = true
	}

	list, err := container.List()
	if err != nil {
		fatal(err)
	}
	tags := loadTagIndex()
	var shown []*container.Container
	hidden := 0
	for _, c := range list {
		if *last >= 0 && len(shown) >= *last {
			break
		}
		if !*all && !alive(c) {
			hidden++
			continue
		}
		if !psMatch(c, f, tags) {
			continue
		}
		shown = append(shown, c)
	}
	if *quiet {
		for _, c := range shown {
			if *noTrunc {
				fmt.Println(c.ID)
			} else {
				fmt.Println(c.ShortID())
			}
		}
		return
	}
	if *format != "" {
		var rows []any
		for _, c := range shown {
			rows = append(rows, newPsRow(c, imageRef(c, tags), *noTrunc))
		}
		if *format == "json" {
			*format = "{{json .}}"
		}
		printFormatted(*format, rows, psHeaders)
		return
	}
	if len(shown) == 0 {
		fmt.Println(dimmed("  nothing running · kaiten run IMAGE or kaiten up to start something"))
		if hidden > 0 {
			fmt.Println(dimmed(fmt.Sprintf("  %d stopped %s · kaiten ps -a to see %s", hidden, plural(hidden, "container", "containers"), plural(hidden, "it", "them"))))
		}
		return
	}

	groups := map[string][]*container.Container{}
	var order []string
	for _, c := range shown {
		g := c.Config.Labels["kaiten.project"]
		if _, ok := groups[g]; !ok {
			order = append(order, g)
		}
		groups[g] = append(groups[g], c)
	}
	sort.SliceStable(order, func(i, j int) bool { return order[i] != "" && (order[j] == "" || order[i] < order[j]) })

	fmt.Println()
	for _, g := range order {
		cs := groups[g]
		title := g
		if title == "" {
			title = "containers"
		}
		running := 0
		for _, c := range cs {
			if c.State.Status == container.Running {
				running++
			}
		}
		fmt.Printf("  %s  %s\n", accent(title), dimmed(fmt.Sprintf("%d of %d running", running, len(cs))))
		var rows [][]string
		for _, c := range cs {
			rows = append(rows, []string{dot(c), c.Name, dimmed(imageRef(c, tags)), state(c), portList(c), memory(c)})
		}
		table("   ", rows)
		fmt.Println()
	}
	if hidden > 0 {
		fmt.Println(dimmed(fmt.Sprintf("  %d stopped %s hidden · kaiten ps -a shows %s", hidden, plural(hidden, "container", "containers"), plural(hidden, "it", "them"))))
	}
}

func alive(c *container.Container) bool {
	switch c.State.Status {
	case container.Running, container.Paused, container.Restarting:
		return true
	}
	return false
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func dot(c *container.Container) string {
	switch c.State.Status {
	case container.Running:
		return good("●")
	case container.Paused, container.Restarting:
		return warn("◐")
	case container.Exited:
		if c.State.ExitCode != 0 {
			return bad("✕")
		}
	}
	return dimmed("○")
}

func state(c *container.Container) string {
	s := c.State
	switch s.Status {
	case container.Running:
		return "up " + ago(s.StartedAt)
	case container.Paused:
		return warn("paused")
	case container.Restarting:
		return warn(fmt.Sprintf("restarting · exit %d", s.ExitCode))
	case container.Exited:
		if s.ExitCode != 0 {
			return bad(fmt.Sprintf("exited %d", s.ExitCode)) + dimmed(" · "+ago(s.FinishedAt)+" ago")
		}
		return dimmed("exited · " + ago(s.FinishedAt) + " ago")
	}
	return dimmed("created")
}

func imageRef(c *container.Container, tags tagIndex) string {
	for _, t := range tags[c.Config.ImageID] {
		if strings.HasPrefix(t, c.Config.Image) {
			return t
		}
	}
	if t := tags[c.Config.ImageID]; len(t) > 0 {
		return t[0]
	}
	return c.Config.Image
}

func psMatch(c *container.Container, f filters, tags tagIndex) bool {
	return f.any("name", func(v string) bool { return strings.Contains(c.Name, v) }) &&
		f.any("id", func(v string) bool { return strings.HasPrefix(c.ID, v) }) &&
		f.any("status", func(v string) bool { return string(c.State.Status) == v }) &&
		f.any("health", func(v string) bool { return healthOf(c) == v }) &&
		f.any("exited", func(v string) bool { return c.State.Status == container.Exited && strconv.Itoa(c.State.ExitCode) == v }) &&
		f.any("ancestor", func(v string) bool {
			return c.Config.Image == v || strings.HasPrefix(c.Config.ImageID, v) ||
				strings.HasPrefix(c.Config.ImageID, "sha256:"+v) || slices.Contains(tags[c.Config.ImageID], v)
		}) &&
		allLabels(c.Config.Labels, f["label"])
}

func allLabels(labels map[string]string, specs []string) bool {
	for _, spec := range specs {
		if !labelMatch(labels, spec) {
			return false
		}
	}
	return true
}

func portList(c *container.Container) string {
	var out []string
	for _, p := range c.Config.Ports {
		host := p.HostIP
		if host == "" {
			host = "0.0.0.0"
		}
		spec := fmt.Sprintf("%s → %d", net.JoinHostPort(host, strconv.Itoa(p.HostPort)), p.ContainerPort)
		if p.Proto == "udp" {
			spec += "/udp"
		}
		out = append(out, spec)
	}
	return cool(strings.Join(out, ", "))
}

func memory(c *container.Container) string {
	if c.State.Status != container.Running {
		return ""
	}
	if n := cgroupStat(c, "memory.current", ""); n > 0 {
		return dimmed(progress.Human(n))
	}
	return ""
}
