// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"os"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/pty"
	"github.com/Gthamsrim1/kaiten/internal/registry"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

const debugScript = `ln -s /proc/1/root /target 2>/dev/null; cd /target && exec "$@"`

func cmdDebug(args []string) {
	cmd := newCommand("debug", "[OPTIONS] CONTAINER [COMMAND] [ARG...]")
	ref := cmd.string("image", "alpine", "image with the tools; it needs a shell")
	rest := cmd.parse(args)
	if len(rest) == 0 {
		cmd.Usage()
		os.Exit(1)
	}
	target, err := container.Find(rest[0])
	if err != nil {
		fatal(err)
	}
	if target.State.Status != container.Running {
		fatalf("container %s is not running (kaiten why %s)", target.Name, target.Name)
	}
	img, err := registry.Ensure(*ref, "missing", os.Stderr)
	if err != nil {
		fatal(err)
	}
	run := rest[1:]
	if len(run) == 0 {
		run = []string{"sh"}
	}
	c, err := container.New("", container.Config{
		Image: *ref, ImageID: img.ID, Cmd: append([]string{"sh", "-c", debugScript, "sh"}, run...),
		Env:      append(append([]string(nil), img.Config.Env...), `PS1=`+target.Name+` (debug) \w # `),
		Hostname: target.Config.Hostname, Interactive: true, Tty: pty.IsTerminal(os.Stdin) && isTerminal(os.Stdout),
		Network: "container:" + target.ID, PidOf: target.ID, AutoRemove: true, StopTimeout: 1,
		CapAdd: []string{"SYS_PTRACE", "NET_ADMIN"},
	})
	if err != nil {
		fatal(err)
	}
	if c.Config.Tty {
		fmt.Fprintln(os.Stderr, dimmed("  tools from "+*ref+" · the files of "+target.Name+" are in /target · exit leaves it running"))
	}
	code, err := runtime.Start(c, true)
	if err != nil {
		runtime.Remove(container.Dir(c.ID))
		fatal(err)
	}
	os.Exit(code)
}
