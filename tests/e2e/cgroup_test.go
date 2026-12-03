// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

type inspected struct {
	ID    string
	State struct {
		Status   string
		ShimPid  int
		Pid      int
		ExitCode int
	}
}

func inspectState(t *testing.T, name string) inspected {
	t.Helper()
	var out []inspected
	if err := json.Unmarshal([]byte(ok(t, "inspect", name)), &out); err != nil || len(out) != 1 {
		t.Fatalf("inspect %s: %v", name, err)
	}
	return out[0]
}

func cgroupPath(pid int) string {
	b, _ := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", pid))
	return strings.TrimSpace(string(b))
}

func TestShimOutsideContainerCgroup(t *testing.T) {
	setup(t)
	r := k(t, "", "run", "-d", "--name", "oom", "--network", "none", "-m", "32m", image,
		"sh", "-c", "sleep 1; x=$(head -c 300000000 /dev/zero | tr '\\0' a); echo survived")
	if r.code != 0 {
		t.Skip("resource limits need a systemd user session:", r.err)
	}
	defer k(t, "", "rm", "-f", "oom")
	s := inspectState(t, "oom")
	if shim, init := cgroupPath(s.State.ShimPid), cgroupPath(s.State.Pid); !strings.HasSuffix(shim, "/supervisor") || !strings.HasSuffix(init, "/payload") {
		t.Fatalf("shim in %q, container in %q", shim, init)
	}
	eventually(t, "the container to be killed for memory", func() bool {
		return inspectState(t, "oom").State.Status == "exited"
	})
	if s := inspectState(t, "oom"); s.State.ExitCode != 137 {
		t.Errorf("exit code %d, want 137 recorded by a surviving shim", s.State.ExitCode)
	}
	if strings.Contains(ok(t, "logs", "oom"), "survived") {
		t.Error("the memory limit was not applied")
	}
}

func TestShimCrashLeavesNoOrphans(t *testing.T) {
	setup(t)
	ok(t, "run", "-d", "--name", "orphan", "--network", "none", image, "sleep", "600")
	s := inspectState(t, "orphan")
	if !strings.Contains(cgroupPath(s.State.Pid), "kaiten-") {
		t.Skip("containers run without a systemd scope")
	}
	syscall.Kill(s.State.ShimPid, syscall.SIGKILL)
	eventually(t, "the shim to die", func() bool { return syscall.Kill(s.State.ShimPid, 0) != nil })
	state, _ := os.ReadFile(filepath.Join(os.Getenv("KAITEN_ROOT"), "containers", s.ID, "state.json"))
	ok(t, "ps", "-a")
	saved, _ := os.ReadFile(filepath.Join(os.Getenv("KAITEN_ROOT"), "containers", s.ID, "state.json"))
	if !strings.Contains(string(state), `"running"`) || !strings.Contains(string(saved), `"exited"`) {
		t.Errorf("ps did not save the dead shim's state:\nbefore %s\nafter %s", state, saved)
	}
	ok(t, "rm", "orphan")
	eventually(t, "the orphaned process to be killed", func() bool { return syscall.Kill(s.State.Pid, 0) != nil })
}
