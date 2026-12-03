// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func crash(t *testing.T, name string) {
	t.Helper()
	s := inspectState(t, name)
	syscall.Kill(s.State.Pid, syscall.SIGKILL)
	syscall.Kill(s.State.ShimPid, syscall.SIGKILL)
	eventually(t, name+" to look dead", func() bool { return inspectState(t, name).State.Status == "exited" })
}

func TestSystemBootRestartsContainers(t *testing.T) {
	setup(t)
	ok(t, "run", "-d", "--init", "--name", "bootalways", "--restart", "always", "--network", "none", image, "sleep", "600")
	ok(t, "run", "-d", "--init", "--name", "bootunless", "--restart", "unless-stopped", "--network", "none", image, "sleep", "600")
	ok(t, "run", "-d", "--init", "--name", "bootno", "--network", "none", image, "sleep", "600")
	defer k(t, "", "rm", "-f", "bootalways", "bootunless", "bootno")
	ok(t, "stop", "bootunless")
	for _, n := range []string{"bootalways", "bootno"} {
		crash(t, n)
	}

	out := ok(t, "system", "boot")
	if !strings.Contains(out, "bootalways") || strings.Contains(out, "bootunless") || strings.Contains(out, "bootno") {
		t.Errorf("system boot started:\n%s", out)
	}
	for name, want := range map[string]string{"bootalways": "running", "bootunless": "exited", "bootno": "exited"} {
		if got := inspectState(t, name).State.Status; got != want {
			t.Errorf("%s is %s after boot, want %s", name, got, want)
		}
	}

	unit := ok(t, "generate", "systemd", "bootalways")
	if !strings.Contains(unit, "start --attach bootalways") || !strings.Contains(unit, "ExecStop=") {
		t.Errorf("unit:\n%s", unit)
	}
}

func TestSystemBootRecreatesPod(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "kaiten.yml"), []byte("name: bootpod\nservices:\n  a:\n    image: "+image+
		"\n    init: true\n    restart: always\n    command: sleep 600\n"), 0o644)
	if r := inDir(t, dir, "up", "-d"); r.code != 0 {
		t.Fatalf("up: %s", r.err)
	}
	defer inDir(t, dir, "down")
	var pod struct{ Pid int }
	data, err := os.ReadFile(filepath.Join(os.Getenv("KAITEN_ROOT"), "pods", "bootpod.json"))
	if err != nil {
		t.Skip("project runs without a pod (no pasta)")
	}
	json.Unmarshal(data, &pod)
	crash(t, "bootpod-a")
	syscall.Kill(pod.Pid, syscall.SIGKILL)

	ok(t, "system", "boot")
	if got := inspectState(t, "bootpod-a").State.Status; got != "running" {
		t.Fatalf("bootpod-a is %s after boot", got)
	}
	if out := ok(t, "exec", "bootpod-a", "echo", "up"); out != "up\n" {
		t.Errorf("exec after boot: %q", out)
	}
}
