// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

func cmdPs(args []string) {
	cmd := newCommand("ps", "[OPTIONS]")
	all := cmd.bool("a,all", "show all containers (default shows just running)")
	quiet := cmd.bool("q,quiet", "only display container IDs")
	cmd.parse(args)

	list, err := container.List()
	if err != nil {
		fatal(err)
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 3, ' ', 0)
	if !*quiet {
		fmt.Fprintln(w, "CONTAINER ID\tIMAGE\tCOMMAND\tCREATED\tSTATUS\tPORTS\tNAMES")
	}
	for _, c := range list {
		if !*all && c.State.Status != container.Running && c.State.Status != container.Paused && c.State.Status != container.Restarting {
			continue
		}
		if *quiet {
			fmt.Println(c.ShortID())
			continue
		}
		command := strings.Join(c.Config.Cmd, " ")
		if len(command) > 20 {
			command = command[:19] + "…"
		}
		fmt.Fprintf(w, "%s\t%s\t%q\t%s ago\t%s\t%s\t%s\n", c.ShortID(), c.Config.Image, command,
			since(c.Created), status(c), ports(c), c.Name)
	}
	w.Flush()
}

func status(c *container.Container) string {
	s := c.State
	switch s.Status {
	case container.Running:
		return "Up " + since(s.StartedAt)
	case container.Paused:
		return "Up " + since(s.StartedAt) + " (Paused)"
	case container.Exited:
		return fmt.Sprintf("Exited (%d) %s ago", s.ExitCode, since(s.FinishedAt))
	case container.Restarting:
		return fmt.Sprintf("Restarting (%d) %s ago", s.ExitCode, since(s.FinishedAt))
	}
	return "Created"
}

func ports(c *container.Container) string {
	var out []string
	for _, p := range c.Config.Ports {
		ip := p.HostIP
		if ip == "" {
			ip = "0.0.0.0"
		}
		out = append(out, fmt.Sprintf("%s:%d->%d/%s", ip, p.HostPort, p.ContainerPort, p.Proto))
	}
	return strings.Join(out, ", ")
}

func since(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d seconds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d minutes", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d hours", int(d.Hours()))
	}
	return fmt.Sprintf("%d days", int(d.Hours()/24))
}

func eachContainer(names []string, fn func(c *container.Container) error) {
	failed := false
	for _, n := range names {
		c, err := container.Find(n)
		if err == nil {
			err = fn(c)
		}
		if err != nil {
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
