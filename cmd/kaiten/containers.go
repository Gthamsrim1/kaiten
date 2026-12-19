// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/network"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
	"github.com/Gthamsrim1/kaiten/internal/trash"
)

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
	runtime.KillAll(c)
	return trash.Put(container.Dir(c.ID))
}

func deleteContainer(c *container.Container) error {
	runtime.KillAll(c)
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
	c, err := container.Find(names[0])
	if err != nil {
		fatal(err)
	}
	if err := container.Rename(c.ID, names[1]); err != nil {
		fatal(err)
	}
	if network.Joined(c) {
		for _, n := range c.Config.Networks {
			network.SyncHosts(n.Network)
		}
	}
}

func cmdPort(args []string) {
	rest := newCommand("port", "CONTAINER [PRIVATE_PORT[/PROTO]]").parse(args)
	if len(rest) == 0 || len(rest) > 2 {
		fatalf("port requires a container and an optional private port")
	}
	c, err := container.Find(rest[0])
	if err != nil {
		fatal(err)
	}
	found := false
	for _, p := range c.Config.Ports {
		ip := p.HostIP
		if ip == "" {
			ip = "0.0.0.0"
		}
		addr := net.JoinHostPort(ip, strconv.Itoa(p.HostPort))
		if len(rest) == 1 {
			fmt.Printf("%d/%s -> %s\n", p.ContainerPort, p.Proto, addr)
			continue
		}
		port, proto, _ := strings.Cut(rest[1], "/")
		if port == strconv.Itoa(p.ContainerPort) && (proto == "" || proto == p.Proto) {
			fmt.Println(addr)
			found = true
		}
	}
	if len(rest) == 2 && !found {
		fatalf("no public port '%s' published for %s", rest[1], c.Name)
	}
}
