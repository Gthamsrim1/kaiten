// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"golang.org/x/sys/unix"
)

func Wait(c *container.Container, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	if fd, err := unix.PidfdOpen(c.State.ShimPid, 0); err == nil && c.State.ShimPid > 0 {
		defer unix.Close(fd)
		if !container.Alive(c.State.ShimPid, c.ID) {
			return true
		}
		ms := -1
		if timeout > 0 {
			ms = int(timeout.Milliseconds())
		}
		for {
			n, err := unix.Poll([]unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}, ms)
			if err == unix.EINTR {
				if timeout > 0 {
					ms = max(int(time.Until(deadline).Milliseconds()), 0)
				}
				continue
			}
			return err != nil || n > 0
		}
	}
	for container.Alive(c.State.ShimPid, c.ID) {
		if timeout > 0 && time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
	return true
}

func scopeDir(c *container.Container) string {
	uid := strconv.Itoa(os.Getuid())
	m, _ := filepath.Glob("/sys/fs/cgroup/user.slice/user-" + uid + ".slice/user@" + uid + ".service/*/kaiten-" + c.ShortID() + ".scope")
	if len(m) == 0 {
		return ""
	}
	return m[0]
}

func KillAll(c *container.Container) bool {
	scope := scopeDir(c)
	if scope == "" {
		return false
	}
	target := filepath.Join(scope, payloadDir)
	if c.State.ShimPid > 0 && container.Alive(c.State.ShimPid, c.ID) {
		if _, err := os.Stat(target); err != nil {
			return false
		}
	} else if _, err := os.Stat(target); err != nil {
		target = scope
	}
	if os.WriteFile(filepath.Join(target, "cgroup.kill"), []byte("1"), 0) != nil {
		return false
	}
	for range 100 {
		if procs, _ := os.ReadFile(filepath.Join(target, "cgroup.procs")); len(procs) == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	return true
}

func CgroupDir(c *container.Container) (string, error) {
	if c.State.Pid == 0 {
		return "", fmt.Errorf("container %s is not running", c.Name)
	}
	dir, err := cgroupOf(c.State.ShimPid)
	if err != nil {
		return "", err
	}
	if !strings.Contains(dir, ".scope") || !strings.Contains(dir, "kaiten-") {
		return "", fmt.Errorf("container %s has no cgroup (no systemd user session)", c.Name)
	}
	if filepath.Base(dir) == supervisorDir {
		dir = filepath.Join(filepath.Dir(dir), payloadDir)
	}
	return dir, nil
}
