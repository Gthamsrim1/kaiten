// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/progress"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
	"github.com/Gthamsrim1/kaiten/internal/snapshot"
)

func volumeSnapshot(args []string) {
	names := newCommand("volume snapshot", "VOLUME [NAME]").parse(args)
	if len(names) == 0 || len(names) > 2 {
		fatalf("usage: kaiten volume snapshot VOLUME [NAME]")
	}
	name := time.Now().Format("20060102-150405")
	if len(names) == 2 {
		name = names[1]
	}
	resume, err := pauseUsers(names[0])
	if err != nil {
		resume()
		fatal(err)
	}
	s, added, err := snapshot.Take(names[0], name)
	resume()
	if err != nil {
		fatal(err)
	}
	fmt.Printf("%s saved %s@%s · %s, %s new\n", good("●"), s.Volume, s.Name, progress.Human(s.Size), progress.Human(added))
	fmt.Println(dimmed("  go back with: kaiten volume restore " + s.Volume + "@" + s.Name))
}

func pauseUsers(volume string) (func(), error) {
	var paused []*container.Container
	signal.Ignore(syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	resume := func() {
		for _, c := range paused {
			if err := runtime.Unpause(c); err != nil {
				fmt.Fprintf(os.Stderr, "kaiten: %s is still paused: %v\n", c.Name, err)
			}
		}
		signal.Reset(syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	}
	for _, n := range volumeUsers(volume) {
		c, err := container.Find(n)
		if err != nil || c.State.Status != container.Running {
			continue
		}
		if err := runtime.Pause(c); err != nil {
			return resume, fmt.Errorf("pause %s while its data is copied: %w; stop it first", c.Name, err)
		}
		fmt.Fprintln(os.Stderr, dimmed("  "+c.Name+" is paused while its data is copied"))
		paused = append(paused, c)
	}
	return resume, nil
}

func volumeRestore(args []string) {
	names := newCommand("volume restore", "VOLUME[@SNAPSHOT]").parse(args)
	if len(names) != 1 {
		fatalf("usage: kaiten volume restore VOLUME[@SNAPSHOT]")
	}
	volume, name, _ := strings.Cut(names[0], "@")
	var busy []string
	for _, n := range volumeUsers(volume) {
		if c, err := container.Find(n); err == nil && !stopped(c) && c.State.Status != container.Created {
			busy = append(busy, n)
		}
	}
	if len(busy) > 0 {
		fatalf("volume %s is in use; stop what uses it first: kaiten stop %s", volume, strings.Join(busy, " "))
	}
	s, replaced, err := snapshot.Restore(volume, name)
	if err != nil {
		fatal(err)
	}
	fmt.Printf("%s restored %s from %s, saved %s ago\n", good("●"), s.Volume, s.Name, ago(s.Created))
	if replaced {
		fmt.Println(dimmed("  the data it replaced is in " + s.Volume + "@" + snapshot.BeforeRestore))
	}
}

func volumeSnapshots(args []string) {
	if len(args) > 0 && args[0] == "rm" {
		for _, n := range newCommand("volume snapshots rm", "VOLUME@SNAPSHOT...").parse(args[1:]) {
			volume, name, ok := strings.Cut(n, "@")
			if !ok || name == "" {
				fatalf("%s: name one snapshot as VOLUME@SNAPSHOT", n)
			}
			freed, err := snapshot.Remove(volume, name)
			if err != nil {
				fatal(err)
			}
			fmt.Println(n, dimmed("· freed "+progress.Human(freed)))
		}
		return
	}
	if len(newCommand("volume snapshots", "[rm VOLUME@SNAPSHOT...]").parse(args)) > 0 {
		fatalf("usage: kaiten volume snapshots [rm VOLUME@SNAPSHOT...]")
	}
	list := snapshot.List()
	if len(list) == 0 {
		fmt.Println(dimmed("  no snapshots · kaiten volume snapshot VOLUME saves one"))
		return
	}
	rows := [][]string{dfHeader("snapshot", "saved", "size")}
	for _, s := range list {
		rows = append(rows, []string{s.Volume + "@" + s.Name, ago(s.Created) + " ago", progress.Human(s.Size)})
	}
	table("  ", rows)
}
