// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/progress"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

func cmdPs(args []string) {
	cmd := newCommand("ps", "[OPTIONS]")
	all := cmd.bool("a,all", "also show stopped containers")
	quiet := cmd.bool("q,quiet", "only print container IDs")
	cmd.parse(args)

	list, err := container.List()
	if err != nil {
		fatal(err)
	}
	var shown []*container.Container
	hidden := 0
	for _, c := range list {
		if !*all && !alive(c) {
			hidden++
			continue
		}
		shown = append(shown, c)
	}
	if *quiet {
		for _, c := range shown {
			fmt.Println(c.ShortID())
		}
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
			rows = append(rows, []string{dot(c), c.Name, imageName(c), state(c), portList(c), memory(c)})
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

func imageName(c *container.Container) string {
	if tags := image.TagsOf(c.Config.ImageID); len(tags) > 0 {
		for _, t := range tags {
			if strings.HasPrefix(t, c.Config.Image) {
				return dimmed(t)
			}
		}
		return dimmed(tags[0])
	}
	return dimmed(c.Config.Image)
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

func eachContainer(names []string, fn func(c *container.Container) error) {
	errs := make([]error, len(names))
	var wg sync.WaitGroup
	for i, n := range names {
		wg.Go(func() {
			c, err := container.Find(n)
			if err == nil {
				err = fn(c)
			}
			errs[i] = err
		})
	}
	wg.Wait()
	failed := false
	for i, n := range names {
		if err := errs[i]; err != nil {
			fmt.Fprintln(os.Stderr, "kaiten:", err)
			failed = true
			continue
		}
		fmt.Println(n)
	}
	if failed {
		os.Exit(1)
	}
}

func cmdStop(args []string) {
	cmd := newCommand("stop", "[OPTIONS] CONTAINER [CONTAINER...]")
	t := cmd.int("t,time", -1, "seconds to wait before killing")
	eachContainer(cmd.parse(args), func(c *container.Container) error {
		return runtime.Stop(c, stopTimeout(c, *t))
	})
}

func cmdRestart(args []string) {
	cmd := newCommand("restart", "[OPTIONS] CONTAINER [CONTAINER...]")
	t := cmd.int("t,time", -1, "seconds to wait before killing")
	eachContainer(cmd.parse(args), func(c *container.Container) error {
		if err := runtime.Stop(c, stopTimeout(c, *t)); err != nil {
			return err
		}
		c, err := container.Load(c.ID)
		if err != nil {
			return err
		}
		_, err = runtime.Start(c, false)
		return err
	})
}

func stopTimeout(c *container.Container, flag int) time.Duration {
	if flag < 0 {
		flag = c.Config.StopTimeout
	}
	return time.Duration(flag) * time.Second
}

func cmdKill(args []string) {
	cmd := newCommand("kill", "[OPTIONS] CONTAINER [CONTAINER...]")
	sig := cmd.string("s,signal", "KILL", "signal to send")
	eachContainer(cmd.parse(args), func(c *container.Container) error {
		return runtime.Kill(c, runtime.ParseSignal(*sig))
	})
}

func cmdPause(args []string) {
	eachContainer(newCommand("pause", "CONTAINER...").parse(args), runtime.Pause)
}

func cmdUnpause(args []string) {
	eachContainer(newCommand("unpause", "CONTAINER...").parse(args), runtime.Unpause)
}

func cmdRm(args []string) {
	cmd := newCommand("rm", "[OPTIONS] CONTAINER [CONTAINER...]")
	force := cmd.bool("f,force", "kill and remove a running container")
	cmd.bool("v,volumes", "accepted for docker compatibility")
	eachContainer(cmd.parse(args), func(c *container.Container) error {
		return removeContainer(c, *force)
	})
}

func removeContainer(c *container.Container, force bool) error {
	if s := c.State.Status; s == container.Running || s == container.Paused || s == container.Restarting {
		if !force {
			return fmt.Errorf("container %s is running: stop it first or use --force", c.Name)
		}
		runtime.Kill(c, 9)
		runtime.Wait(c, 10*time.Second)
	}
	return runtime.Remove(container.Dir(c.ID))
}

func cmdWait(args []string) {
	eachContainerQuiet(newCommand("wait", "CONTAINER...").parse(args), func(c *container.Container) error {
		runtime.Wait(c, 0)
		c, err := container.Load(c.ID)
		if err == nil {
			fmt.Println(c.State.ExitCode)
		}
		return err
	})
}

func eachContainerQuiet(names []string, fn func(c *container.Container) error) {
	for _, n := range names {
		c, err := container.Find(n)
		if err == nil {
			err = fn(c)
		}
		if err != nil {
			fatal(err)
		}
	}
}

func cmdRename(args []string) {
	names := newCommand("rename", "CONTAINER NEW_NAME").parse(args)
	if len(names) != 2 {
		fatalf("rename requires exactly 2 arguments")
	}
	if _, err := container.Find(names[1]); err == nil {
		fatalf("container name %q is already in use", names[1])
	}
	c, err := container.Find(names[0])
	if err != nil {
		fatal(err)
	}
	c.Name = names[1]
	if err := container.Save(c); err != nil {
		fatal(err)
	}
}

func cmdPort(args []string) {
	eachContainerQuiet(newCommand("port", "CONTAINER").parse(args), func(c *container.Container) error {
		for _, p := range c.Config.Ports {
			fmt.Printf("%d/%s -> 0.0.0.0:%d\n", p.ContainerPort, p.Proto, p.HostPort)
		}
		return nil
	})
}

func cmdInspect(args []string) {
	var out []any
	for _, n := range newCommand("inspect", "NAME|ID...").parse(args) {
		if c, err := container.Find(n); err == nil {
			out = append(out, struct {
				*container.Container
				State container.State
			}{c, c.State})
			continue
		}
		img, err := imageGet(n)
		if err != nil {
			fatalf("no such object: %s", n)
		}
		out = append(out, img)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.Encode(out)
}
