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
	"time"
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

func TestSystemBootSkipsContainersNeverStarted(t *testing.T) {
	setup(t)
	ok(t, "create", "--name", "bootnever", "--restart", "always", "--network", "none", image, "sleep", "600")
	defer k(t, "", "rm", "-f", "bootnever")
	if out := ok(t, "system", "boot"); strings.Contains(out, "bootnever") {
		t.Errorf("system boot started a container that was only created: %q", out)
	}
	if r := k(t, "", "create", "--restart", "allways", image, "true"); r.code == 0 || !strings.Contains(r.err, "restart policy") {
		t.Errorf("misspelt restart policy accepted: %q", r.err)
	}
}

func TestShutdownStopsRestartingContainers(t *testing.T) {
	setup(t)
	ok(t, "run", "-d", "--init", "--name", "shutdown", "--restart", "unless-stopped", "--network", "none", image, "sleep", "600")
	defer k(t, "", "rm", "-f", "shutdown")
	s := inspectState(t, "shutdown")
	syscall.Kill(s.State.ShimPid, syscall.SIGTERM)
	eventually(t, "the container to stop", func() bool { return inspectState(t, "shutdown").State.Status == "exited" })
	time.Sleep(time.Second)
	if got := inspectState(t, "shutdown").State.Status; got != "exited" {
		t.Fatalf("container is %s after its supervisor was told to terminate", got)
	}
	if out := ok(t, "system", "boot"); !strings.Contains(out, "shutdown") {
		t.Errorf("a container stopped by a shutdown did not start at boot: %q", out)
	}
}

func TestSystemBootEnable(t *testing.T) {
	setup(t)
	fake, config := t.TempDir(), t.TempDir()
	calls := filepath.Join(fake, "calls")
	for _, tool := range []string{"systemctl", "loginctl"} {
		os.WriteFile(filepath.Join(fake, tool), []byte("#!/bin/sh\necho "+tool+" \"$@\" >> "+calls+"\n"), 0o755)
	}
	t.Setenv("PATH", fake+":"+os.Getenv("PATH"))
	t.Setenv("XDG_CONFIG_HOME", config)
	ok(t, "run", "-d", "--init", "--name", "bootlisted", "--restart", "always", "--network", "none", image, "sleep", "600")
	defer k(t, "", "rm", "-f", "bootlisted")

	if out := ok(t, "system", "boot", "--enable"); !strings.Contains(out, "bootlisted") {
		t.Errorf("--enable does not list what will start: %q", out)
	}
	file := filepath.Join(config, "systemd", "user", "kaiten-boot.service")
	unit, _ := os.ReadFile(file)
	for _, want := range []string{"ExecStart=\"" + bin + "\" system boot", "KillMode=process", "Environment=\"KAITEN_ROOT=" + os.Getenv("KAITEN_ROOT") + "\"", "WantedBy=default.target"} {
		if !strings.Contains(string(unit), want) {
			t.Errorf("unit lacks %q:\n%s", want, unit)
		}
	}
	ok(t, "system", "boot", "--disable")
	if _, err := os.Stat(file); err == nil {
		t.Error("--disable left the unit behind")
	}
	log, _ := os.ReadFile(calls)
	for _, want := range []string{"systemctl --user enable kaiten-boot.service", "systemctl --user disable kaiten-boot.service"} {
		if !strings.Contains(string(log), want) {
			t.Errorf("never ran %q:\n%s", want, log)
		}
	}
}

func TestProjectsSurviveAReboot(t *testing.T) {
	setup(t)
	for name, networks := range map[string][2]string{"bootshared": {}, "bootsplit": {"\n    networks: [front, back]", "\n    networks: [back]"}} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			os.WriteFile(filepath.Join(dir, "kaiten.yml"), []byte("name: "+name+"\nservices:\n  a:\n    image: "+image+
				"\n    init: true\n    restart: unless-stopped\n    command: [sh, -c, 'while true; do echo served | nc -l -p 8099; done']"+networks[0]+
				"\n  b:\n    image: "+image+"\n    init: true\n    restart: always\n    command: sleep 600"+networks[1]+"\n"), 0o644)
			if r := inDir(t, dir, "up", "-d"); r.code != 0 {
				t.Skipf("up: %s", r.err)
			}
			defer inDir(t, dir, "down")
			served := func() bool {
				return strings.Contains(k(t, "", "exec", name+"-b", "nc", "-w", "2", "a", "8099").out, "served")
			}
			eventually(t, "b to reach a", served)

			var pod struct{ Pid int }
			data, _ := os.ReadFile(filepath.Join(os.Getenv("KAITEN_ROOT"), "pods", name+".json"))
			json.Unmarshal(data, &pod)
			for _, c := range []string{name + "-a", name + "-b"} {
				syscall.Kill(inspectState(t, c).State.ShimPid, syscall.SIGTERM)
			}
			if pod.Pid > 0 {
				syscall.Kill(pod.Pid, syscall.SIGTERM)
			}
			for _, c := range []string{name + "-a", name + "-b"} {
				eventually(t, c+" to stop", func() bool { return inspectState(t, c).State.Status == "exited" })
			}

			out := ok(t, "system", "boot")
			if !strings.Contains(out, name+"-a") || !strings.Contains(out, name+"-b") {
				t.Errorf("system boot started only: %q", out)
			}
			eventually(t, "b to reach a after the reboot", served)
		})
	}
}
