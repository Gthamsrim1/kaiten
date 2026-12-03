// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

func cmdTop(args []string) {
	cmd := newCommand("top", "CONTAINER [ps OPTIONS]")
	rest := cmd.parse(args)
	if len(rest) == 0 {
		cmd.Usage()
		os.Exit(1)
	}
	c, err := container.Find(rest[0])
	if err != nil {
		fatal(err)
	}
	if c.State.Status != container.Running {
		fatalf("container %s is not running", c.Name)
	}
	psArgs := rest[1:]
	if len(psArgs) == 0 {
		psArgs = []string{"-ef"}
	}
	pids := containerPids(c)
	if len(pids) > 0 {
		psArgs = append([]string{"-p", strings.Join(slices.Sorted(maps.Keys(pids)), ",")}, psArgs...)
	}
	out, err := exec.Command("ps", psArgs...).Output()
	if err != nil {
		fatalf("ps %s: %v", strings.Join(psArgs, " "), err)
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	col := slices.Index(strings.Fields(lines[0]), "PID")
	if col < 0 {
		fatalf("ps %s: no PID column in its output", strings.Join(psArgs, " "))
	}
	fmt.Println(lines[0])
	for _, l := range lines[1:] {
		if f := strings.Fields(l); len(f) > col && pids[f[col]] {
			fmt.Println(l)
		}
	}
}

func containerPids(c *container.Container) map[string]bool {
	pids := map[string]bool{}
	if dir, err := runtime.CgroupDir(c); err == nil && strings.HasSuffix(dir, "/payload") {
		if data, err := os.ReadFile(filepath.Join(dir, "cgroup.procs")); err == nil {
			for _, p := range strings.Fields(string(data)) {
				pids[p] = true
			}
			return pids
		}
	}
	ns, _ := os.Readlink("/proc/" + strconv.Itoa(c.State.Pid) + "/ns/pid")
	procs, _ := filepath.Glob("/proc/[0-9]*")
	for _, p := range procs {
		if other, _ := os.Readlink(p + "/ns/pid"); other == ns && ns != "" {
			pids[filepath.Base(p)] = true
		}
	}
	return pids
}

func procIO(pid, key string) int64 {
	data, _ := os.ReadFile("/proc/" + pid + "/io")
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(line, key+": "); ok {
			n, _ := strconv.ParseInt(v, 10, 64)
			return n
		}
	}
	return 0
}

func memTotal() int64 {
	data, _ := os.ReadFile("/proc/meminfo")
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(line, "MemTotal:"); ok {
			kb, _ := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(v), " kB"), 10, 64)
			return kb << 10
		}
	}
	return 0
}

func matches(c *container.Container, names []string) bool {
	for _, n := range names {
		if c.Name == n || strings.HasPrefix(c.ID, n) {
			return true
		}
	}
	return false
}

func cgroupStat(c *container.Container, file, key string) int64 {
	dir, err := runtime.CgroupDir(c)
	if err != nil {
		return 0
	}
	data, _ := os.ReadFile(filepath.Join(dir, file))
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if key == "" && len(f) == 1 {
			n, _ := strconv.ParseInt(f[0], 10, 64)
			return n
		}
		if len(f) == 2 && f[0] == key {
			n, _ := strconv.ParseInt(f[1], 10, 64)
			return n
		}
	}
	return 0
}
