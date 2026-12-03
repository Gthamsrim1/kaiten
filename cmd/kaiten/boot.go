// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

func cmdBoot(args []string) {
	newCommand("system boot", "").parse(args)
	list, err := container.List()
	if err != nil {
		fatal(err)
	}
	failed := false
	for i := len(list) - 1; i >= 0; i-- {
		c := list[i]
		if !startsAtBoot(c) {
			continue
		}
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
	if alive(c) {
		return false
	}
	policy, _, _ := strings.Cut(c.Config.Restart, ":")
	switch policy {
	case "always":
		return true
	case "unless-stopped":
		return !container.StoppedByUser(c.ID)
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
		fmt.Print(bootUnit(self))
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

func bootUnit(self string) string {
	return fmt.Sprintf(`[Unit]
Description=Start kaiten containers that restart always or unless stopped
Wants=network-online.target
After=network-online.target

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=%s system boot

[Install]
WantedBy=default.target
`, self)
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
