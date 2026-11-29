// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
)

func joinScope(c *container.Container, pid int) error {
	unit := "kaiten-" + c.ShortID() + ".scope"
	props := []string{"PIDs", "au", "1", strconv.Itoa(pid), "Delegate", "b", "true"}
	if c.Config.Memory > 0 {
		props = append(props, "MemoryMax", "t", strconv.FormatInt(c.Config.Memory, 10))
	}
	if c.Config.CPUs > 0 {
		props = append(props, "CPUQuotaPerSecUSec", "t", strconv.FormatInt(int64(c.Config.CPUs*1e6), 10))
	}
	if c.Config.PidsLimit > 0 {
		props = append(props, "TasksMax", "t", strconv.FormatInt(c.Config.PidsLimit, 10))
	}

	args := append([]string{"--user", "call", "org.freedesktop.systemd1", "/org/freedesktop/systemd1",
		"org.freedesktop.systemd1.Manager", "StartTransientUnit", "ssa(sv)a(sa(sv))",
		unit, "fail", strconv.Itoa(len(props) / 3)}, props...)
	args = append(args, "0")

	out, err := exec.Command("busctl", args...).CombinedOutput()
	if err == nil {
		err = waitForCgroup(pid, unit)
	}
	if err != nil {
		if c.Config.Memory > 0 || c.Config.CPUs > 0 || c.Config.PidsLimit > 0 {
			return fmt.Errorf("resource limits need a systemd user session: %v %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	return nil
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

func CgroupDir(c *container.Container) (string, error) {
	if c.State.Pid == 0 {
		return "", fmt.Errorf("container %s is not running", c.Name)
	}
	data, err := os.ReadFile("/proc/" + strconv.Itoa(c.State.ShimPid) + "/cgroup")
	if err != nil {
		return "", err
	}
	path := strings.TrimSpace(strings.TrimPrefix(string(data), "0::"))
	if !strings.Contains(path, ".scope") || !strings.Contains(path, "kaiten-") {
		return "", fmt.Errorf("container %s has no cgroup (no systemd user session)", c.Name)
	}
	return "/sys/fs/cgroup" + path, nil
}
