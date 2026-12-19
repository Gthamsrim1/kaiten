// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

func cmdUpdate(args []string) {
	cmd := newCommand("update", "[OPTIONS] CONTAINER [CONTAINER...]")
	restart := cmd.string("restart", "", "restart policy: no, always, unless-stopped, on-failure[:N]")
	memory := cmd.string("m,memory", "", "memory limit (e.g. 512m); 0 removes the limit")
	cpus := cmd.string("cpus", "", "number of CPUs (e.g. 1.5); 0 removes the limit")
	pids := cmd.int("pids-limit", -1, "maximum number of processes; 0 removes the limit")
	names := cmd.parse(args)
	if len(names) == 0 || *restart == "" && *memory == "" && *cpus == "" && *pids < 0 {
		cmd.Usage()
		os.Exit(1)
	}
	change := func(cfg *container.Config) error {
		var err error
		if *restart != "" {
			if err := container.CheckRestart(*restart); err != nil {
				return err
			}
			if *restart != "no" && cfg.AutoRemove {
				return errors.New("a container started with --rm cannot have a restart policy")
			}
			cfg.Restart = *restart
		}
		if *memory != "" {
			if cfg.Memory, err = container.ParseBytes(*memory); err != nil || cfg.Memory < 0 {
				return fmt.Errorf("invalid --memory %q", *memory)
			}
		}
		if *cpus != "" {
			if cfg.CPUs, err = strconv.ParseFloat(*cpus, 64); err != nil || !(cfg.CPUs >= 0) {
				return fmt.Errorf("invalid --cpus %q", *cpus)
			}
		}
		if *pids >= 0 {
			cfg.PidsLimit = int64(*pids)
		}
		return nil
	}
	failed := false
	for _, n := range names {
		c, err := runtime.Update(n, change)
		if err != nil {
			fmt.Fprintf(os.Stderr, "kaiten: %s: %v\n", n, err)
			failed = true
			continue
		}
		fmt.Println(n)
		if *restart != "" {
			hintBoot(c.Config)
		}
	}
	if failed {
		os.Exit(1)
	}
}
