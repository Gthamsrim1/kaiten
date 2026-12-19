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
	"syscall"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"golang.org/x/sys/unix"
)

func running(c *container.Container) error {
	switch c.State.Status {
	case container.Running, container.Paused, container.Restarting:
		return nil
	}
	return fmt.Errorf("container %s is not running", c.Name)
}

func signalPid1(c *container.Container, sig syscall.Signal) error {
	if c.State.Pid <= 0 {
		return nil
	}
	err := syscall.Kill(c.State.Pid, sig)
	if err == syscall.ESRCH {
		return nil
	}
	return err
}

func Kill(c *container.Container, sig syscall.Signal) error {
	if err := running(c); err != nil {
		return err
	}
	if c.State.Status == container.Paused && sig != syscall.SIGKILL {
		return fmt.Errorf("container %s is paused; unpause it first", c.Name)
	}
	if sig == syscall.SIGKILL || c.State.Status == container.Restarting {
		markStopped(c)
	}
	err := signalPid1(c, sig)
	if err == nil {
		c.Event("kill", "signal", strconv.Itoa(int(sig)))
	}
	if sig == syscall.SIGKILL {
		KillAll(c)
	}
	return err
}

func Stop(c *container.Container, timeout time.Duration) error {
	if running(c) != nil {
		return nil
	}
	markStopped(c)
	if c.State.Status == container.Paused {
		Unpause(c)
	}
	if err := signalPid1(c, ParseSignal(c.Config.StopSignal)); err != nil {
		return err
	}
	defer c.Event("stop")
	if timeout > 0 && Wait(c, timeout) {
		return nil
	}
	if c, err := container.Load(c.ID); err == nil {
		signalPid1(c, syscall.SIGKILL)
	}
	Wait(c, 10*time.Second)
	return nil
}

func markStopped(c *container.Container) {
	os.WriteFile(container.Dir(c.ID, "stopped"), nil, 0o644)
}

func Pause(c *container.Container) error   { return freeze(c, "1", container.Paused) }
func Unpause(c *container.Container) error { return freeze(c, "0", container.Running) }

func freeze(c *container.Container, v string, status container.Status) error {
	if err := running(c); err != nil {
		return err
	}
	dir, err := CgroupDir(c)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "cgroup.freeze"), []byte(v), 0); err != nil {
		return err
	}
	c.State.Status = status
	if err := container.SaveState(c.ID, c.State); err != nil {
		return err
	}
	c.Event(map[container.Status]string{container.Paused: "pause", container.Running: "unpause"}[status])
	return nil
}

func ParseSignal(s string) syscall.Signal {
	if s == "" {
		return syscall.SIGTERM
	}
	if n, err := strconv.Atoi(s); err == nil {
		return syscall.Signal(n)
	}
	s = strings.ToUpper(s)
	if !strings.HasPrefix(s, "SIG") {
		s = "SIG" + s
	}
	if sig := unix.SignalNum(s); sig != 0 {
		return sig
	}
	return syscall.SIGTERM
}
