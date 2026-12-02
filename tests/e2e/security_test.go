// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const dockerCaps = "CapBnd:\t00000000a80425fb"

func TestSeccomp(t *testing.T) {
	setup(t)
	run := func(extra ...string) string {
		args := append([]string{"run", "--rm", "--network", "none"}, extra...)
		return ok(t, append(args, image, "sh", "-c",
			"grep Seccomp: /proc/self/status; unshare -U true 2>/dev/null; echo unshare=$?; mount -t tmpfs x /mnt 2>/dev/null; echo mount=$?")...)
	}
	if out := run(); !strings.Contains(out, "Seccomp:\t2") || !strings.Contains(out, "unshare=1") || !strings.Contains(out, "mount=1") {
		t.Errorf("default profile not enforced:\n%s", out)
	}
	if out := run("--security-opt", "seccomp=unconfined"); !strings.Contains(out, "Seccomp:\t0") {
		t.Errorf("seccomp=unconfined still filtered:\n%s", out)
	}
	if out := run("--privileged"); !strings.Contains(out, "Seccomp:\t0") || !strings.Contains(out, "mount=0") {
		t.Errorf("--privileged is filtered:\n%s", out)
	}

	profile := filepath.Join(t.TempDir(), "p.json")
	os.WriteFile(profile, []byte(`{"defaultAction":"SCMP_ACT_ALLOW","syscalls":[{"names":["mkdir","mkdirat"],"action":"SCMP_ACT_ERRNO"}]}`), 0o644)
	out := ok(t, "run", "--rm", "--network", "none", "--security-opt", "seccomp="+profile, image, "sh", "-c",
		"mkdir /tmp/d 2>/dev/null; echo mkdir=$?; touch /tmp/f; echo touch=$?")
	if out != "mkdir=1\ntouch=0\n" {
		t.Errorf("custom profile: %q", out)
	}
	if r := k(t, "", "run", "--rm", "--security-opt", "apparmor=x", image, "true"); r.code == 0 {
		t.Error("unsupported --security-opt accepted")
	}
	if out := ok(t, "run", "--rm", "--network", "none", "--security-opt", "no-new-privileges", image, "grep", "NoNewPrivs:", "/proc/self/status"); !strings.Contains(out, "1") {
		t.Errorf("no-new-privileges: %q", out)
	}
}

func TestExecIsConfined(t *testing.T) {
	setup(t)
	k(t, "", "rm", "-f", "sec")
	ok(t, "run", "-d", "--name", "sec", "--network", "none", image, "sleep", "600")
	defer k(t, "", "rm", "-f", "sec")

	out := ok(t, "exec", "sec", "sh", "-c", "grep -E 'CapBnd|Seccomp:' /proc/self/status; readlink /proc/self/ns/mnt; readlink /proc/1/ns/mnt; cat /proc/1/comm")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if !strings.Contains(out, dockerCaps) || !strings.Contains(out, "Seccomp:\t2") {
		t.Errorf("exec'd process is not confined like the container:\n%s", out)
	}
	if len(lines) != 5 || lines[2] != lines[3] || lines[4] != "sleep" {
		t.Errorf("exec'd process is not in the container's mount and pid namespaces:\n%s", out)
	}
	if r := k(t, "", "exec", "sec", "nosuchcmd"); r.code != 127 {
		t.Errorf("missing command exited %d, want 127", r.code)
	}
	if r := k(t, "", "exec", "sec", "sh", "-c", "exit 7"); r.code != 7 {
		t.Errorf("exit code %d, want 7", r.code)
	}
	if out := ok(t, "exec", "-w", "/tmp", "sec", "pwd"); out != "/tmp\n" {
		t.Errorf("exec -w: %q", out)
	}
}

func TestNoLeakedDescriptors(t *testing.T) {
	setup(t)
	k(t, "", "rm", "-f", "fds")
	ok(t, "run", "-d", "--name", "fds", "--network", "none", "--init", image, "sleep", "600")
	defer k(t, "", "rm", "-f", "fds")

	list := "ls /proc/self/fd | tr '\\n' ' '"
	if out := ok(t, "run", "--rm", "--network", "none", image, "sh", "-c", list); out != "0 1 2 3 " {
		t.Errorf("run: open descriptors %q, want only stdio (3 is ls's own)", out)
	}
	if out := ok(t, "exec", "fds", "sh", "-c", list); out != "0 1 2 3 " {
		t.Errorf("exec: open descriptors %q, want only stdio (3 is ls's own)", out)
	}
	for _, fd := range []string{"3", "4", "5", "6", "7"} {
		r := k(t, "", "run", "--rm", "--network", "none", "-w", "/proc/self/fd/"+fd, image, "pwd")
		if r.code == 0 {
			t.Errorf("-w /proc/self/fd/%s started in %q", fd, r.out)
		}
	}
}

func TestHostBinaryIsHidden(t *testing.T) {
	setup(t)
	k(t, "", "rm", "-f", "exe")
	ok(t, "run", "-d", "--name", "exe", "--network", "none", "--init", image, "sleep", "600")
	defer k(t, "", "rm", "-f", "exe")

	r := k(t, "", "exec", "exe", "sh", "-c", "cat /proc/1/comm; readlink /proc/1/exe || echo hidden; head -c1 /proc/1/exe >/dev/null 2>&1 || echo unreadable")
	if r.out != "kaiten-init\nhidden\nunreadable\n" {
		t.Errorf("/proc/1/exe of kaiten-init is reachable: %q %q", r.out, r.err)
	}
	if out := ok(t, "exec", "exe", "sh", "-c", "readlink /proc/self/exe"); strings.TrimSpace(out) != "/bin/busybox" {
		t.Errorf("exec'd command lost its own dumpable state: %q", out)
	}
}
