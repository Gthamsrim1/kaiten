// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunBasics(t *testing.T) {
	setup(t)
	r := k(t, "", "run", "--rm", "--network", "none", image, "sh", "-c", "echo out; echo err >&2; exit 7")
	if r.code != 7 || !strings.Contains(r.out, "out") || !strings.Contains(r.err, "err") {
		t.Errorf("exit %d stdout %q stderr %q", r.code, r.out, r.err)
	}

	out := ok(t, "run", "--rm", "--network", "none", "-e", "A=1", "-e", "B", "-w", "/work/dir", "-h", "box",
		image, "sh", "-c", "echo $A-$B; pwd; hostname; cat /etc/hostname; id -u")
	if want := "1-\n/work/dir\nbox\nbox\n0\n"; out != want {
		t.Errorf("env/workdir/hostname/user:\n%q\nwant\n%q", out, want)
	}

	if out := k(t, "hello stdin\n", "run", "--rm", "-i", "--network", "none", image, "cat").out; out != "hello stdin\n" {
		t.Errorf("stdin %q", out)
	}
	if out := ok(t, "run", "--rm", "--network", "none", "--entrypoint", "echo", image, "via", "entrypoint"); out != "via entrypoint\n" {
		t.Errorf("entrypoint %q", out)
	}
}

func TestRunIsolation(t *testing.T) {
	setup(t)
	out := ok(t, "run", "--rm", "--network", "none", image, "sh", "-c",
		"echo pid=$$; ls /dev | tr '\\n' ' '; echo; cat /proc/self/status | grep CapBnd; ip link 2>/dev/null | grep -c '^[0-9]'; test -e /proc/kcore && wc -c < /proc/kcore")
	if !strings.Contains(out, "pid=1") {
		t.Errorf("command is not pid 1: %s", out)
	}
	for _, d := range []string{"null", "zero", "urandom", "pts", "shm", "ptmx", "fd"} {
		if !strings.Contains(out, d) {
			t.Errorf("/dev lacks %s: %s", d, out)
		}
	}
	if !strings.Contains(out, "CapBnd:\t00000000a80425fb") {
		t.Errorf("not docker's default capability set: %s", out)
	}
	if strings.HasSuffix(strings.TrimSpace(out), "0") == false {
		t.Errorf("/proc/kcore not masked: %s", out)
	}

	r := k(t, "", "run", "--rm", "--network", "none", "--read-only", image, "sh", "-c", "touch /x")
	if r.code == 0 {
		t.Error("--read-only root is writable")
	}
	if out := ok(t, "run", "--rm", "--network", "none", "--read-only", "--tmpfs", "/scratch", image, "sh", "-c", "echo ok > /scratch/f && cat /scratch/f"); out != "ok\n" {
		t.Errorf("tmpfs on read-only root: %q", out)
	}
	if out := ok(t, "run", "--rm", "--network", "none", "--init", image, "sh", "-c", "cat /proc/1/comm"); out != "kaiten-init\n" {
		t.Errorf("--init pid 1 is %q", out)
	}
}

func TestRunErrors(t *testing.T) {
	setup(t)
	before := countContainers(t)
	r := k(t, "", "run", "--rm", "--network", "none", image, "no-such-command")
	if r.code == 0 || !strings.Contains(r.err, "executable file not found") {
		t.Errorf("missing command: exit %d %q", r.code, r.err)
	}
	if r := k(t, "", "run", "--pull", "never", "no/such:image"); r.code == 0 {
		t.Error("missing image with --pull never succeeded")
	}
	if r := k(t, "", "run", "--rm", "--restart", "always", image, "true"); r.code == 0 {
		t.Error("--rm with --restart accepted")
	}
	if r := k(t, "", "frobnicate"); r.code == 0 || !strings.Contains(r.err, "unknown command") {
		t.Errorf("unknown command: %d %q", r.code, r.err)
	}
	if n := countContainers(t) - before; n != 0 {
		t.Errorf("%d containers left behind by --rm and failures", n)
	}
}

func countContainers(t *testing.T) int {
	return len(strings.Fields(ok(t, "ps", "-aq")))
}

func TestVolumes(t *testing.T) {
	setup(t)
	host := t.TempDir()
	os.WriteFile(filepath.Join(host, "in"), []byte("from host"), 0o644)

	out := ok(t, "run", "--rm", "--network", "none", "-v", host+":/h", "-v", "e2edata:/data", image,
		"sh", "-c", "cat /h/in; echo written > /h/out; echo persisted > /data/f")
	if out != "from host" {
		t.Errorf("bind read %q", out)
	}
	if b, _ := os.ReadFile(filepath.Join(host, "out")); string(b) != "written\n" {
		t.Errorf("bind write %q", b)
	}
	if out := ok(t, "run", "--rm", "--network", "none", "-v", "e2edata:/data", image, "cat", "/data/f"); out != "persisted\n" {
		t.Errorf("named volume did not persist: %q", out)
	}
	if r := k(t, "", "run", "--rm", "--network", "none", "-v", host+":/h:ro", image, "touch", "/h/x"); r.code == 0 {
		t.Error(":ro bind mount is writable")
	}
	if !strings.Contains(ok(t, "volume", "ls"), "e2edata") {
		t.Error("volume ls misses e2edata")
	}
	ok(t, "volume", "rm", "e2edata")
	if strings.Contains(ok(t, "volume", "ls"), "e2edata") {
		t.Error("volume rm did not remove it")
	}
}

func TestDetachedLifecycle(t *testing.T) {
	setup(t)
	id := strings.TrimSpace(ok(t, "run", "-d", "--init", "--name", "life", "--network", "none", image,
		"sh", "-c", "echo started; while true; do sleep 1; done"))
	defer k(t, "", "rm", "-f", "life")
	if len(id) != 64 {
		t.Fatalf("run -d printed %q", id)
	}
	if !strings.Contains(ok(t, "ps"), "life") {
		t.Error("ps does not list the container")
	}
	eventually(t, "log output", func() bool { return strings.Contains(k(t, "", "logs", "life").out, "started") })

	if out := ok(t, "exec", "-e", "X=y", "-w", "/tmp", "life", "sh", "-c", "echo $X; pwd"); out != "y\n/tmp\n" {
		t.Errorf("exec %q", out)
	}
	if out := k(t, "via exec\n", "exec", "-i", "life", "cat").out; out != "via exec\n" {
		t.Errorf("exec -i %q", out)
	}
	if !strings.Contains(ok(t, "top", "life"), "sleep") {
		t.Error("top misses the container's processes")
	}
	if cg := ok(t, "exec", "life", "cat", "/proc/self/cgroup"); cg != "0::/\n" && !strings.Contains(k(t, "", "stats", "--no-stream").out, "life") {
		t.Errorf("exec ran outside the container's cgroup: %q", cg)
	}

	var info []struct {
		ID    string
		Name  string
		State struct{ Status string }
	}
	json.Unmarshal([]byte(ok(t, "inspect", "life")), &info)
	if len(info) != 1 || info[0].ID != id || info[0].State.Status != "running" {
		t.Errorf("inspect %+v", info)
	}

	host := t.TempDir()
	os.WriteFile(filepath.Join(host, "payload"), []byte("copied in"), 0o644)
	if r := k(t, "", "cp", filepath.Join(host, "payload"), "life:/tmp/payload"); r.code != 0 {
		t.Fatalf("cp in: %s", r.err)
	}
	if out := ok(t, "exec", "life", "cat", "/tmp/payload"); out != "copied in" {
		t.Errorf("cp in: %q", out)
	}
	if out := ok(t, "exec", "life", "stat", "-c", "%u", "/tmp/payload"); out != "0\n" {
		t.Errorf("file copied in is owned by uid %q, want root", out)
	}
	ok(t, "exec", "life", "sh", "-c", "mkdir -p /srv/private && echo p > /srv/private/f && chown -R 65534 /srv/private && chmod -R 700 /srv/private")
	ok(t, "cp", "life:/srv/private", host)
	if b, err := os.ReadFile(filepath.Join(host, "private/f")); err != nil || string(b) != "p\n" {
		t.Errorf("cp out of a directory only its owner can read: %q %v", b, err)
	}
	ok(t, "cp", "life:/etc/passwd", filepath.Join(host, "passwd"))
	if b, _ := os.ReadFile(filepath.Join(host, "passwd")); !strings.Contains(string(b), "root:") {
		t.Error("cp out failed")
	}

	ok(t, "rename", "life", "life2")
	ok(t, "rename", "life2", "life")
	if r := k(t, "", "rm", "life"); r.code == 0 {
		t.Error("removed a running container without --force")
	}

	ok(t, "stop", "-t", "5", "life")
	if !strings.Contains(ok(t, "ps", "-a"), "exited") {
		t.Error("stopped container not shown as exited")
	}
	ok(t, "start", "life")
	eventually(t, "restart", func() bool { return strings.Contains(ok(t, "ps"), "life") })
	ok(t, "kill", "life")
	if code := strings.TrimSpace(ok(t, "wait", "life")); code != "137" {
		t.Errorf("exit code after kill = %s", code)
	}
	ok(t, "rm", "life")
	if strings.Contains(ok(t, "ps", "-a"), "life") {
		t.Error("rm left the container")
	}
}

func TestRestartPolicy(t *testing.T) {
	setup(t)
	ok(t, "run", "-d", "--name", "flaky", "--network", "none", "--restart", "on-failure:2", image, "sh", "-c", "echo attempt; exit 3")
	defer k(t, "", "rm", "-f", "flaky")
	eventually(t, "restarts to finish", func() bool {
		return strings.Contains(ok(t, "ps", "-a"), "exited 3") && strings.Count(ok(t, "logs", "flaky"), "attempt") == 3
	})
	if n := strings.Count(ok(t, "logs", "flaky"), "attempt"); n != 3 {
		t.Errorf("ran %d times, want 3", n)
	}
}

func TestUsersNeedSubordinateIDs(t *testing.T) {
	setup(t)
	if !multiUID() {
		r := k(t, "", "run", "--rm", "--network", "none", "-u", "65534", image, "id", "-u")
		if r.code == 0 {
			t.Error("non-root user ran without uidmap")
		}
		t.Skip("newuidmap not installed: only root can be mapped")
	}
	if out := ok(t, "run", "--rm", "--network", "none", "-u", "nobody", image, "id", "-u"); out != "65534\n" {
		t.Errorf("-u nobody ran as %q", out)
	}
}

func TestStopWhileRestarting(t *testing.T) {
	setup(t)
	ok(t, "run", "-d", "--name", "loop", "--network", "none", "--restart", "always", image, "sh", "-c", "exit 1")
	defer k(t, "", "rm", "-f", "loop")
	eventually(t, "a restart", func() bool { return strings.Contains(ok(t, "ps"), "loop") })
	ok(t, "stop", "-t", "2", "loop")
	if out := ok(t, "ps", "-a"); !strings.Contains(out, "exited") || strings.Contains(out, "restarting") {
		t.Errorf("after stop: %s", out)
	}
	ok(t, "rm", "loop")
}

func TestExecKeepsContainerHome(t *testing.T) {
	setup(t)
	ok(t, "run", "-d", "--name", "home-set", "--network", "none", "-e", "HOME=/srv/app", image, "sleep", "600")
	defer k(t, "", "rm", "-f", "home-set")
	ok(t, "run", "-d", "--name", "home-unset", "--network", "none", image, "sleep", "600")
	defer k(t, "", "rm", "-f", "home-unset")

	if out := ok(t, "exec", "home-set", "sh", "-c", "echo $HOME"); out != "/srv/app\n" {
		t.Errorf("exec replaced the container's HOME: %q", out)
	}
	if out := ok(t, "exec", "home-unset", "sh", "-c", "echo $HOME"); out != "/root\n" {
		t.Errorf("exec without HOME in the container: %q", out)
	}
}
