// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"golang.org/x/sys/unix"
)

func limits(cfg container.Config) map[string]string {
	out := map[string]string{"memory.max": "max", "memory.swap.max": "max", "cpu.max": "max 100000", "pids.max": "max"}
	if cfg.Memory > 0 {
		out["memory.max"] = strconv.FormatInt(cfg.Memory, 10)
		out["memory.swap.max"] = out["memory.max"]
	}
	if cfg.CPUs > 0 {
		out["cpu.max"] = fmt.Sprintf("%d 100000", int64(cfg.CPUs*100000))
	}
	if cfg.PidsLimit > 0 {
		out["pids.max"] = strconv.FormatInt(cfg.PidsLimit, 10)
	}
	return out
}

func setLimits(cgroup string, want map[string]string) error {
	for file, v := range want {
		path := filepath.Join(cgroup, file)
		if _, err := os.Stat(path); err != nil && (v == "max" || v == "max 100000" || file == "memory.swap.max") {
			continue
		}
		if err := os.WriteFile(path, []byte(v), 0); err != nil {
			return fmt.Errorf("set %s: %w", file, err)
		}
	}
	return nil
}

func Update(name string, change func(*container.Config) error) (*container.Container, error) {
	var c *container.Container
	return c, container.WithLock(func() error {
		var err error
		if c, err = container.Find(name); err != nil {
			return err
		}
		old := c.Config
		if err := change(&c.Config); err != nil {
			return err
		}
		resized := old.Memory != c.Config.Memory || old.CPUs != c.Config.CPUs || old.PidsLimit != c.Config.PidsLimit
		if resized && (c.State.Status == container.Running || c.State.Status == container.Paused) {
			cgroup, err := CgroupDir(c)
			if err != nil {
				return err
			}
			if err := setLimits(cgroup, limits(c.Config)); err != nil {
				setLimits(cgroup, limits(old))
				return err
			}
		}
		return container.Save(c)
	})
}

func OOMKills() int {
	dir, ok := PayloadCgroup()
	if !ok {
		return 0
	}
	data, _ := os.ReadFile(filepath.Join(dir, "memory.events"))
	for _, line := range strings.Split(string(data), "\n") {
		if n, ok := strings.CutPrefix(line, "oom_kill "); ok {
			kills, _ := strconv.Atoi(n)
			return kills
		}
	}
	return 0
}

func StartInPIDNamespaceOf(cmd *exec.Cmd, id string) error {
	owner, err := container.Load(id)
	if err != nil {
		return err
	}
	theirs, err := os.Open(fmt.Sprintf("/proc/%d/ns/pid", owner.State.Pid))
	if err != nil {
		return fmt.Errorf("container %s is not running: %w", owner.Name, err)
	}
	defer theirs.Close()
	started := make(chan error)
	go func() {
		goruntime.LockOSThread()
		if err := unix.Setns(int(theirs.Fd()), unix.CLONE_NEWPID); err != nil {
			started <- fmt.Errorf("join the processes of %s: %w", owner.Name, err)
			return
		}
		started <- cmd.Start()
	}()
	return <-started
}
