// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWhy(t *testing.T) {
	setup(t)
	defer k(t, "", "rm", "-f", "why1", "why2", "why3")
	k(t, "", "run", "--name", "why1", "--network", "none", image, "sh", "-c", `printf '\033[31mlisten EADDRINUSE\033[0m\n' >&2; exit 2`)
	out := ok(t, "why", "why1")
	if !strings.Contains(out, "error code 2") || !strings.Contains(out, "port it listens on is taken") || !strings.Contains(out, "│ listen EADDRINUSE\n") {
		t.Errorf("why: %q", out)
	}
	ok(t, "run", "-d", "--init", "--name", "why2", "--network", "none", image, "sleep", "600")
	if out := ok(t, "why", "why2"); !strings.Contains(out, "running normally") {
		t.Errorf("why, running: %s", out)
	}
	ok(t, "stop", "why2")
	if out := ok(t, "why", "why2"); !strings.Contains(out, "You stopped it") {
		t.Errorf("why, stopped: %s", out)
	}
	if r := k(t, "", "run", "--name", "why3", "--network", "none", "-m", "32m", image, "sh", "-c", "x=$(head -c 300000000 /dev/zero | tr '\\0' a); echo survived"); r.code == 125 {
		t.Skip("resource limits need a systemd user session:", r.err)
	}
	if out := ok(t, "why", "why3"); !strings.Contains(out, "memory limit of 32m") || !strings.Contains(out, "-m 64m") {
		t.Errorf("why, out of memory: %s", out)
	}
	if out := ok(t, "inspect", "why3"); !strings.Contains(out, `"OOMKilled": true`) {
		t.Error("inspect does not report the out of memory kill")
	}
	k(t, "", "run", "--name", "why4", "--network", "none", image, "sh", "-c", "kill -9 $$; exit 137")
	defer k(t, "", "rm", "-f", "why4")
	if out := ok(t, "inspect", "why4"); strings.Contains(out, `"OOMKilled": true`) {
		t.Error("exit code 137 was reported as out of memory")
	}
}

func TestDebug(t *testing.T) {
	setup(t)
	defer k(t, "", "rm", "-f", "dbg")
	ok(t, "run", "-d", "--init", "--name", "dbg", "--network", "none", "-u", map[bool]string{true: "1000", false: "0"}[multiUID()], "--cap-drop", "ALL",
		"--tmpfs", "/scratch", image, "sh", "-c", "echo inside > /scratch/note; exec sleep 654")
	eventually(t, "the container's file", func() bool { return k(t, "", "exec", "dbg", "cat", "/scratch/note").code == 0 })
	before := ok(t, "diff", "dbg")
	r := k(t, "", "debug", "--image", image, "dbg", "sh", "-c", "pwd; cat scratch/note; ps | grep -c '[s]leep 654'; hostname; echo tool > /only-here; [ $(readlink /proc/self/ns/net) = $(readlink /proc/1/ns/net) ] && echo same-network")
	if r.code != 0 {
		t.Fatalf("debug: %d %s %s", r.code, r.out, r.err)
	}
	lines := strings.Split(strings.TrimSpace(r.out), "\n")
	if len(lines) != 5 || lines[0] != "/target" || lines[1] != "inside" || lines[2] == "0" || lines[4] != "same-network" {
		t.Errorf("debug sees %q", lines)
	}
	if after := ok(t, "diff", "dbg"); after != before {
		t.Errorf("debugging changed the container: %s", after)
	}
	if inspectState(t, "dbg").State.Status != "running" {
		t.Error("the container stopped after the debug shell ended")
	}
	if n := len(strings.Fields(ok(t, "ps", "-aq"))); n != 1 {
		t.Errorf("%d containers after debug", n)
	}
	if r := k(t, "", "debug", "--image", image, "dbg", "sh", "-c", "exit 9"); r.code != 9 {
		t.Errorf("debug returned %d, the command exited with 9", r.code)
	}

	cmd := exec.Command(bin, "debug", "--image", image, "dbg", "sleep", "600")
	cmd.Start()
	eventually(t, "the debug process", func() bool { return len(strings.Fields(ok(t, "ps", "-q"))) == 2 })
	ok(t, "stop", "dbg")
	cmd.Wait()
	eventually(t, "the debug container to end with its target", func() bool { return len(strings.Fields(ok(t, "ps", "-aq"))) == 1 })
	if r := k(t, "", "debug", "--image", image, "dbg"); r.code == 0 || !strings.Contains(r.err, "not running") {
		t.Errorf("debug of a stopped container: %d %s", r.code, r.err)
	}
}

func TestVolumeSnapshots(t *testing.T) {
	root := ownRoot(t)
	owner := "0:0"
	if multiUID() {
		owner = "70:70"
	}
	script := "echo v1 > /db/rows; head -c 4000000 /dev/urandom > /db/blob; ln -s /etc/passwd /db/link; chown -R " + owner + " /db; chmod 700 /db; chmod 644 /db/rows; touch /ready; while :; do sleep 0.1; done"
	ok(t, "run", "-d", "--init", "--name", "db", "--network", "none", "-v", "data:/db", image, "sh", "-c", script)
	eventually(t, "the data", func() bool { return k(t, "", "exec", "db", "test", "-e", "/ready").code == 0 })
	r := k(t, "", "volume", "snapshot", "data", "before")
	if r.code != 0 {
		if strings.Contains(r.err, "pause") {
			t.Skip("pausing needs a systemd user session")
		}
		t.Fatalf("snapshot: %s", r.err)
	}
	if !strings.Contains(r.out, "saved data@before") || inspectState(t, "db").State.Status != "running" {
		t.Errorf("snapshot: %s, container %s", r.out, inspectState(t, "db").State.Status)
	}
	sum := ok(t, "exec", "db", "md5sum", "/db/blob")
	if r := k(t, "", "volume", "snapshot", "data", "before"); r.code == 0 {
		t.Error("a snapshot was overwritten")
	}
	for _, bad := range [][]string{{"data", "../x"}, {"data", "before-restore"}, {"nosuch"}, {"../data"}} {
		if r := k(t, "", append([]string{"volume", "snapshot"}, bad...)...); r.code == 0 {
			t.Errorf("snapshot %v accepted", bad)
		}
	}

	ok(t, "exec", "db", "sh", "-c", "echo v2 > /db/rows; rm /db/blob")
	if r := k(t, "", "volume", "restore", "data"); r.code == 0 || !strings.Contains(r.err, "kaiten stop db") {
		t.Errorf("restored under a running container: %d %s", r.code, r.err)
	}
	ok(t, "stop", "db")
	ok(t, "volume", "restore", "data")
	look := func() string {
		return ok(t, "run", "--rm", "--network", "none", "-v", "data:/db", image, "sh", "-c", "cat /db/rows; md5sum /db/blob; stat -c '%u:%g %a' /db /db/rows; readlink /db/link")
	}
	if out := look(); out != "v1\n"+sum+owner+" 700\n"+owner+" 644\n/etc/passwd\n" {
		t.Errorf("restored: %q", out)
	}
	ok(t, "volume", "restore", "data@before-restore")
	if out := ok(t, "run", "--rm", "--network", "none", "-v", "data:/db", image, "sh", "-c", "cat /db/rows; ls /db"); out != "v2\nlink\nrows\n" {
		t.Errorf("going back after a restore: %q", out)
	}

	ok(t, "system", "prune", "-a", "-f")
	ok(t, "volume", "rm", "data")
	ok(t, "undo", "--empty", "-f")
	ok(t, "volume", "restore", "data@before")
	if b, _ := os.ReadFile(filepath.Join(root, "volumes", "data", "volume.json")); !strings.Contains(string(b), `"data"`) {
		t.Errorf("volume metadata after restore: %s", b)
	}
	if out := ok(t, "volume", "snapshots"); !strings.Contains(out, "data@before ") || !strings.Contains(ok(t, "system", "df"), "snapshots") {
		t.Errorf("snapshots: %s", out)
	}
	ok(t, "volume", "snapshots", "rm", "data@before-restore")
	ok(t, "volume", "rm", "data")
	ok(t, "volume", "restore", "data@before")
	ok(t, "volume", "snapshots", "rm", "data@before")
	var chunks int
	filepath.WalkDir(filepath.Join(root, "snapshots", "chunks"), func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			chunks++
		}
		return nil
	})
	if chunks != 0 {
		t.Errorf("%d chunks left after the last snapshot was removed", chunks)
	}
}
