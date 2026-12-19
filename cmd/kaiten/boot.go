// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

func cmdBoot(args []string) {
	cmd := newCommand("system boot", "[--enable | --disable]")
	enable := cmd.bool("enable", "start containers with --restart always or unless-stopped whenever this machine boots")
	disable := cmd.bool("disable", "stop starting containers at boot")
	cmd.parse(args)
	switch {
	case *enable:
		enableBoot()
		return
	case *disable:
		disableBoot()
		return
	}
	list, err := container.List()
	if err != nil {
		fatal(err)
	}
	slices.Reverse(list)
	list = slices.DeleteFunc(list, func(c *container.Container) bool { return !startsAtBoot(c) })
	if slices.ContainsFunc(list, func(c *container.Container) bool { return c.Config.Network != "none" }) {
		awaitRoute(30 * time.Second)
	}
	failed := false
	for _, c := range list {
		if _, err := runtime.Start(c, false); err != nil {
			fmt.Fprintf(os.Stderr, "kaiten: %s: %v\n", c.Name, err)
			failed = true
			continue
		}
		fmt.Println(c.Name)
	}
	if failed {
		os.Exit(1)
	}
}

func startsAtBoot(c *container.Container) bool {
	if alive(c) || c.State.Status == container.Created || !c.Config.RestartsAtBoot() {
		return false
	}
	return c.Config.Restart == "always" || !container.StoppedByUser(c.ID)
}

func awaitRoute(timeout time.Duration) {
	for deadline := time.Now().Add(timeout); time.Now().Before(deadline); time.Sleep(250 * time.Millisecond) {
		if hasDefaultRoute("/proc/net/route", 1, 7, "00000000") || hasDefaultRoute("/proc/net/ipv6_route", 0, 1, strings.Repeat("0", 32)) {
			return
		}
	}
	fmt.Fprintln(os.Stderr, "kaiten: no default route yet; starting containers anyway")
}

func hasDefaultRoute(file string, dst, mask int, zero string) bool {
	data, _ := os.ReadFile(file)
	for line := range strings.Lines(string(data)) {
		f := strings.Fields(line)
		if len(f) > mask && f[dst] == zero && strings.Trim(f[mask], "0") == "" && f[len(f)-1] != "lo" {
			return true
		}
	}
	return false
}

func cmdGenerate(args []string) {
	if len(args) == 0 || args[0] != "systemd" {
		fatalf("usage: kaiten generate systemd CONTAINER | kaiten generate systemd --boot")
	}
	cmd := newCommand("generate systemd", "CONTAINER | --boot")
	boot := cmd.bool("boot", "a unit that starts restart=always and unless-stopped containers at login")
	names := cmd.parse(args[1:])
	self, err := os.Executable()
	if err == nil {
		self, err = filepath.EvalSymlinks(self)
	}
	if err != nil {
		fatal(err)
	}
	if *boot {
		fmt.Print(bootUnit())
		return
	}
	if len(names) != 1 {
		fatalf("generate systemd needs exactly one container")
	}
	c, err := container.Find(names[0])
	if err != nil {
		fatal(err)
	}
	fmt.Print(containerUnit(self, c))
}

func containerUnit(self string, c *container.Container) string {
	return fmt.Sprintf(`[Unit]
Description=kaiten container %[2]s
Wants=network-online.target
After=network-online.target

[Service]
ExecStart=%[1]s start --attach %[2]s
ExecStop=%[1]s stop --time %[3]d %[2]s
Restart=on-failure
TimeoutStopSec=%[4]d
KillMode=mixed

[Install]
WantedBy=default.target
`, self, c.Name, c.Config.StopTimeout, c.Config.StopTimeout+10)
}
