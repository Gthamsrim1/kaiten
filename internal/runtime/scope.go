// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"golang.org/x/sys/unix"
)

func joinScope(c *container.Container, pid int) error {
	unit := "kaiten-" + c.ShortID() + ".scope"
	stopUSec := strconv.Itoa((max(c.Config.StopTimeout, 0) + 5) * 1e6)
	out, err := startScope(unit, pid, "Delegate", "b", "true", "TimeoutStopUSec", "t", stopUSec)
	if err == nil {
		err = waitForCgroup(pid, unit)
	}
	if err == nil {
		err = splitScope(c, pid)
	}
	if err != nil && limited(c) {
		return fmt.Errorf("resource limits need a systemd user session: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func limited(c *container.Container) bool {
	return c.Config.Memory > 0 || c.Config.CPUs > 0 || c.Config.PidsLimit > 0
}

func splitScope(c *container.Container, pid int) error {
	scope, err := cgroupOf(pid)
	if err != nil {
		return err
	}
	for _, d := range []string{supervisorDir, payloadDir} {
		if err := os.Mkdir(filepath.Join(scope, d), 0o755); err != nil && !os.IsExist(err) {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(scope, supervisorDir, "cgroup.procs"), []byte(strconv.Itoa(pid)), 0); err != nil {
		return fmt.Errorf("move the shim out of the container cgroup: %w", err)
	}
	avail, _ := os.ReadFile(filepath.Join(scope, "cgroup.controllers"))
	var enable []string
	for _, ctl := range strings.Fields(string(avail)) {
		if ctl == "memory" || ctl == "pids" || ctl == "cpu" || ctl == "io" {
			enable = append(enable, "+"+ctl)
		}
	}
	if len(enable) > 0 {
		if err := os.WriteFile(filepath.Join(scope, "cgroup.subtree_control"), []byte(strings.Join(enable, " ")), 0); err != nil {
			return fmt.Errorf("enable controllers: %w", err)
		}
	}
	payload := filepath.Join(scope, payloadDir)
	limits := map[string]string{}
	if c.Config.Memory > 0 {
		limits["memory.max"] = strconv.FormatInt(c.Config.Memory, 10)
		if _, err := os.Stat(filepath.Join(payload, "memory.swap.max")); err == nil {
			limits["memory.swap.max"] = strconv.FormatInt(c.Config.Memory, 10)
		}
	}
	if c.Config.CPUs > 0 {
		limits["cpu.max"] = fmt.Sprintf("%d 100000", int64(c.Config.CPUs*100000))
	}
	if c.Config.PidsLimit > 0 {
		limits["pids.max"] = strconv.FormatInt(c.Config.PidsLimit, 10)
	}
	for file, v := range limits {
		if err := os.WriteFile(filepath.Join(payload, file), []byte(v), 0); err != nil {
			return fmt.Errorf("set %s: %w", file, err)
		}
	}
	return nil
}

const (
	supervisorDir = "supervisor"
	payloadDir    = "payload"
)

func cgroupOf(pid int) (string, error) {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cgroup")
	if err != nil {
		return "", err
	}
	return "/sys/fs/cgroup" + strings.TrimSpace(strings.TrimPrefix(string(data), "0::")), nil
}

func PayloadCgroup() (string, bool) {
	self, err := cgroupOf(os.Getpid())
	if err != nil || filepath.Base(self) != supervisorDir {
		return "", false
	}
	return filepath.Join(filepath.Dir(self), payloadDir), true
}

func waitForCgroup(pid int, unit string) error {
	for range 100 {
		data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cgroup")
		if err != nil {
			return err
		}
		if strings.Contains(string(data), unit) {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return fmt.Errorf("timed out joining %s", unit)
}

func enterUserTree(dir string) error {
	if dir == "" {
		return nil
	}
	common, err := cgroupOf(os.Getpid())
	if err != nil {
		return err
	}
	for !strings.HasPrefix(dir+"/", common+"/") {
		common = filepath.Dir(common)
	}
	if unix.Access(filepath.Join(common, "cgroup.procs"), unix.W_OK) == nil {
		return nil
	}
	unit := "kaiten-exec-" + strconv.Itoa(os.Getpid()) + ".scope"
	if out, err := startScope(unit, os.Getpid()); err != nil {
		return fmt.Errorf("%v %s", err, strings.TrimSpace(string(out)))
	}
	return waitForCgroup(os.Getpid(), unit)
}

func startScope(unit string, pid int, props ...string) ([]byte, error) {
	props = append([]string{"PIDs", "au", "1", strconv.Itoa(pid)}, props...)
	args := append([]string{"--user", "call", "org.freedesktop.systemd1", "/org/freedesktop/systemd1",
		"org.freedesktop.systemd1.Manager", "StartTransientUnit", "ssa(sv)a(sa(sv))",
		unit, "fail", strconv.Itoa(len(props) / 3)}, props...)
	return exec.Command("busctl", append(args, "0")...).CombinedOutput()
}
