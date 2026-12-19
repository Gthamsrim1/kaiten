// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestAttach(t *testing.T) {
	setup(t)
	defer k(t, "", "rm", "-f", "att1", "att2", "att3", "att4")
	ok(t, "run", "-d", "-i", "--name", "att1", "--network", "none", image, "sh", "-c", "read x; echo got $x; echo warn >&2; exit 3")
	if r := k(t, "hello\n", "attach", "att1"); r.code != 3 || r.out != "got hello\n" || !strings.Contains(r.err, "warn") {
		t.Errorf("attach with input: %d %q %q", r.code, r.out, r.err)
	}
	if r := k(t, "", "attach", "att1"); r.code == 0 || !strings.Contains(r.err, "not running") {
		t.Errorf("attach to an exited container: %d %q", r.code, r.err)
	}

	ok(t, "run", "-d", "--name", "att2", "--network", "none", image, "sh", "-c", "while [ ! -e /go ]; do echo tick; sleep 0.1; done; exit 4")
	cmd := exec.Command(bin, "attach", "att2")
	out, _ := cmd.StdoutPipe()
	cmd.Start()
	lines := bufio.NewScanner(out)
	if !lines.Scan() || lines.Text() != "tick" {
		t.Errorf("no output from a running container: %q", lines.Text())
	}
	ok(t, "exec", "att2", "touch", "/go")
	for lines.Scan() {
	}
	cmd.Wait()
	if cmd.ProcessState.ExitCode() != 4 {
		t.Errorf("attach returned %d, the container exited with 4", cmd.ProcessState.ExitCode())
	}
	if !strings.Contains(ok(t, "logs", "att2"), "tick") {
		t.Error("attaching took the output away from the log")
	}

	ok(t, "run", "-d", "--init", "--name", "att3", "--network", "none", image, "sleep", "600")
	cmd = exec.Command(bin, "attach", "att3")
	cmd.Start()
	time.Sleep(300 * time.Millisecond)
	cmd.Process.Signal(syscall.SIGINT)
	cmd.Wait()
	if cmd.ProcessState.ExitCode() != 0 || inspectState(t, "att3").State.Status != "running" {
		t.Errorf("Ctrl-C: attach exited %d, container %s", cmd.ProcessState.ExitCode(), inspectState(t, "att3").State.Status)
	}
}

func terminal(t *testing.T) (master, slave *os.File) {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.IoctlSetPointerInt(int(master.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	n, err := unix.IoctlGetUint32(int(master.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	if slave, err = os.OpenFile("/dev/pts/"+strconv.Itoa(int(n)), os.O_RDWR|unix.O_NOCTTY, 0); err != nil {
		t.Fatal(err)
	}
	return master, slave
}

func TestAttachTerminal(t *testing.T) {
	setup(t)
	defer k(t, "", "rm", "-f", "att4")
	ok(t, "run", "-d", "-i", "-t", "--name", "att4", "--network", "none", image, "sh")
	master, slave := terminal(t)
	defer master.Close()
	unix.IoctlSetWinsize(int(master.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: 33, Col: 99})
	cmd := exec.Command(bin, "attach", "att4")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	slave.Close()
	got := make(chan string, 100)
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := master.Read(buf)
			if err != nil {
				close(got)
				return
			}
			got <- string(buf[:n])
		}
	}()
	seen := ""
	waitFor := func(want string) {
		t.Helper()
		for timeout := time.After(10 * time.Second); !strings.Contains(seen, want); {
			select {
			case s, open := <-got:
				if !open {
					t.Fatalf("terminal closed before %q: %q", want, seen)
				}
				seen += s
			case <-timeout:
				t.Fatalf("no %q in %q", want, seen)
			}
		}
	}
	waitFor("detaches")
	master.WriteString("stty size; echo sum-$((40+2))\r")
	waitFor("sum-42")
	waitFor("33 99")
	master.Write([]byte{0x10, 0x11})
	waitFor("detached from att4")
	cmd.Wait()
	if cmd.ProcessState.ExitCode() != 0 || inspectState(t, "att4").State.Status != "running" {
		t.Errorf("detach: exit %d, container %s", cmd.ProcessState.ExitCode(), inspectState(t, "att4").State.Status)
	}
}

func TestUpdate(t *testing.T) {
	setup(t)
	defer k(t, "", "rm", "-f", "upd", "updrm")
	ok(t, "run", "-d", "--name", "upd", "--network", "none", image, "sh", "-c", "while [ ! -e /go ]; do sleep 0.1; done; rm /go; exit 1")
	if r := k(t, "", "update", "upd"); r.code == 0 {
		t.Error("update without options succeeded")
	}
	if r := k(t, "", "update", "--restart", "sometimes", "upd"); r.code == 0 {
		t.Error("invalid restart policy accepted")
	}
	ok(t, "update", "--restart", "always", "upd")
	ok(t, "exec", "upd", "touch", "/go")
	eventually(t, "the new restart policy to apply", func() bool {
		return strings.Contains(ok(t, "inspect", "upd"), `"RestartCount": 1`) && inspectState(t, "upd").State.Status == "running"
	})

	if r := k(t, "", "update", "-m", "64m", "--cpus", "0.5", "--pids-limit", "50", "upd"); r.code != 0 {
		if strings.Contains(r.err, "cgroup") {
			t.Skip("resource limits need a systemd user session")
		}
		t.Fatalf("update: %s", r.err)
	}
	dir := filepath.Join("/sys/fs/cgroup", strings.TrimPrefix(cgroupPath(inspectState(t, "upd").State.Pid), "0::"))
	check := func(want map[string]string) {
		t.Helper()
		for file, v := range want {
			if b, err := os.ReadFile(filepath.Join(dir, file)); err == nil && strings.TrimSpace(string(b)) != v {
				t.Errorf("%s is %q, want %q", file, strings.TrimSpace(string(b)), v)
			}
		}
	}
	check(map[string]string{"memory.max": strconv.Itoa(64 << 20), "cpu.max": "50000 100000", "pids.max": "50"})
	ok(t, "update", "-m", "0", "--cpus", "0", "upd")
	check(map[string]string{"memory.max": "max", "cpu.max": "max 100000", "pids.max": "50"})
	ok(t, "create", "--rm", "--name", "updrm", "--network", "none", image, "true")
	if r := k(t, "", "update", "--restart", "always", "updrm"); r.code == 0 {
		t.Error("a restart policy was added to an --rm container")
	}
}

func TestHistoryAndDiff(t *testing.T) {
	ownRoot(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.sh"), []byte("#!/bin/sh\necho ran\n"), 0o600)
	os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM "+image+"\nCOPY --chmod=755 a.sh /a.sh\nENV A=1\nRUN echo two > /two; mkdir -p /old; echo 1 > /old/a; echo 2 > /old/b\n"), 0o644)
	if r := k(t, "", "build", "-t", "hist:1", dir); r.code != 0 {
		t.Fatalf("build: %s", r.err)
	}
	if out := ok(t, "run", "--rm", "--network", "none", "hist:1", "/a.sh"); out != "ran\n" {
		t.Errorf("COPY --chmod: %q", out)
	}
	check := func(out string) {
		t.Helper()
		run, env, cp := strings.Index(out, "RUN echo two"), strings.Index(out, "ENV A=1"), strings.Index(out, "COPY --chmod=755 a.sh /a.sh")
		if run < 0 || env < run || cp < env {
			t.Errorf("history: %s", out)
		}
	}
	check(ok(t, "history", "hist:1"))
	tarball := filepath.Join(dir, "i.tar")
	ok(t, "save", "-o", tarball, "hist:1")
	root := os.Getenv("KAITEN_ROOT")
	ownRoot(t)
	ok(t, "load", "-i", tarball)
	check(ok(t, "history", "hist:1"))
	t.Setenv("KAITEN_ROOT", root)

	ok(t, "run", "--name", "d", "--network", "none", "-v", "v:/vol", "hist:1", "sh", "-c",
		"echo new > /fresh; echo more >> /two; rm /a.sh; echo x > /vol/x; rm -r /old; mkdir /old; echo 3 > /old/b; mkdir /sub; echo 1 > /sub/f")
	want := "D /a.sh\nA /fresh\nC /old\nD /old/a\nC /old/b\nA /sub\nA /sub/f\nC /two\n"
	if out := ok(t, "diff", "d"); out != want {
		t.Errorf("diff:\n%s\nwant:\n%s", out, want)
	}
	ok(t, "create", "--name", "clean", "--network", "none", "hist:1", "true")
	ok(t, "start", "-a", "clean")
	if out := ok(t, "diff", "clean"); out != "" {
		t.Errorf("diff of an unchanged container: %q", out)
	}
}
