// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/Gthamsrim1/kaiten/internal/attach"
	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/pty"
)

func cmdAttach(args []string) {
	cmd := newCommand("attach", "[OPTIONS] CONTAINER")
	noStdin := cmd.bool("no-stdin", "only show output, do not send input")
	names := cmd.parse(args)
	if len(names) != 1 {
		cmd.Usage()
		os.Exit(1)
	}
	c, err := container.Find(names[0])
	if err != nil {
		fatal(err)
	}
	if c.State.Status != container.Running {
		fatalf("container %s is not running (kaiten start -a %s)", c.Name, c.Name)
	}
	conn, err := attach.Dial(c.ID)
	if err != nil {
		fatalf("cannot attach to %s: it was started by an older kaiten; restart it first", c.Name)
	}
	client := &attach.Client{Conn: conn}
	restore := func() {}
	leave := "Ctrl-C"
	if c.Config.Interactive && !*noStdin {
		client.In = os.Stdin
		if c.Config.Tty && pty.IsTerminal(os.Stdin) {
			client.Terminal, leave = os.Stdin, "Ctrl-P Ctrl-Q"
		}
	}
	if isTerminal(os.Stderr) {
		fmt.Fprintln(os.Stderr, dimmed("  attached to "+c.Name+" · "+leave+" detaches and leaves it running"))
	}
	if client.Terminal != nil {
		if restore, err = pty.MakeRaw(os.Stdin); err != nil {
			fatal(err)
		}
	}
	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		<-interrupted
		restore()
		fmt.Fprintln(os.Stderr, dimmed("\n  ○ detached from "+c.Name+" · it keeps running"))
		os.Exit(0)
	}()
	code, err := client.Run(os.Stdout, os.Stderr)
	restore()
	if errors.Is(err, attach.ErrDetached) {
		fmt.Fprintln(os.Stderr, dimmed("\n  ○ detached from "+c.Name+" · it keeps running"))
		return
	}
	if err != nil {
		fatal(err)
	}
	os.Exit(code)
}
