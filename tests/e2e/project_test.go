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

func inDir(t *testing.T, dir string, args ...string) result {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	var out, errb strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	r := result{out: out.String(), err: errb.String()}
	if exit, ok := err.(*exec.ExitError); ok {
		r.code = exit.ExitCode()
	}
	return r
}

func TestBuildKaitenYML(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "app.sh"), []byte("echo app $VERSION $(cat /built)"), 0o755)
	os.WriteFile(filepath.Join(dir, "kaiten.yml"), []byte(`name: e2eb
images:
  app:
    from: `+image+`
    workdir: /app
    env: {VERSION: "1"}
    steps:
      - run: echo compiled > /built; mkdir -p /cache && date > /cache/stamp
        cache: /cache
      - copy: app.sh ./
    cmd: [sh, /app/app.sh]
`), 0o644)

	if r := inDir(t, dir, "build"); r.code != 0 {
		t.Fatalf("build: %s %s", r.out, r.err)
	}
	if out := ok(t, "run", "--rm", "--network", "none", "e2eb-app:latest"); out != "app 1 compiled\n" {
		t.Errorf("built image ran %q", out)
	}
	if r := inDir(t, dir, "build"); r.code != 0 || !strings.Contains(r.err, "CACHED") {
		t.Errorf("rebuild did not use the cache: %s", r.out)
	}
	if strings.Contains(ok(t, "run", "--rm", "--network", "none", "e2eb-app:latest", "ls", "/cache"), "stamp") {
		t.Error("cache directory content leaked into the image")
	}

	os.WriteFile(filepath.Join(dir, "kaiten.yml"), []byte("images:\n  bad:\n    from: "+image+"\n    steps:\n      - run: exit 4\n"), 0o644)
	if r := inDir(t, dir, "build"); r.code == 0 || !strings.Contains(r.err, "did not complete successfully: exit code: 4") {
		t.Errorf("failing step: %d %s", r.code, r.err)
	}
}

func TestBuildDockerfile(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(`ARG MSG=default
FROM `+image+` AS build
RUN echo "$MSG" > /artifact
FROM `+image+`
COPY --from=build /artifact /artifact
ENV FINAL=yes
CMD ["sh", "-c", "cat /artifact; echo $FINAL"]
`), 0o644)
	if r := k(t, "", "build", "-t", "e2edf:1", "--build-arg", "MSG=from-arg", dir); r.code != 0 {
		t.Fatalf("docker-style build: %s %s", r.out, r.err)
	}
	if out := ok(t, "run", "--rm", "--network", "none", "e2edf:1"); out != "from-arg\nyes\n" {
		t.Errorf("dockerfile image ran %q", out)
	}
}

func TestUpDown(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "kaiten.yml"), []byte(`name: e2estack
services:
  first:
    image: `+image+`
    command: sh -c "touch /tmp/ready; echo first up; sleep 600"
    init: true
    ready: test -f /tmp/ready
  second:
    image: `+image+`
    after: [first]
    init: true
    env: {WHO: "${WHO:-second}"}
    volumes: [store:/store]
    command: sh -c "echo $WHO saw $(grep -c first /etc/hosts) >> /store/log; sleep 600"
`), 0o644)
	defer inDir(t, dir, "down", "-v")

	r := inDir(t, dir, "up", "-d")
	if r.code != 0 || !strings.Contains(r.err, "Container e2estack-first  Healthy") || !strings.Contains(r.err, "Container e2estack-second  Started") {
		t.Fatalf("up: %s %s", r.out, r.err)
	}
	ps := ok(t, "ps")
	if !strings.Contains(ps, "e2estack-first") || !strings.Contains(ps, "e2estack-second") {
		t.Errorf("ps after up:\n%s", ps)
	}
	eventually(t, "second to log", func() bool {
		return strings.Contains(k(t, "", "exec", "e2estack-second", "cat", "/store/log").out, "second saw 1")
	})
	if r := inDir(t, dir, "up", "-d"); !strings.Contains(r.err, "Container e2estack-first  Running") || strings.Contains(r.err, "Created") {
		t.Errorf("second up recreated services: %s", r.out)
	}

	if r := inDir(t, dir, "down"); r.code != 0 || !strings.Contains(r.err, "Container e2estack-first  Removed") || !strings.Contains(r.err, "Removed") {
		t.Fatalf("down: %s %s", r.out, r.err)
	}
	if strings.Contains(ok(t, "ps", "-a"), "e2estack") {
		t.Error("down left containers")
	}
	if !strings.Contains(ok(t, "volume", "ls"), "e2estack_store") {
		t.Error("down without -v removed the volume")
	}
	inDir(t, dir, "up", "-d")
	inDir(t, dir, "down", "-v")
	if strings.Contains(ok(t, "volume", "ls"), "e2estack_store") {
		t.Error("down -v kept the volume")
	}

	if r := inDir(t, t.TempDir(), "up"); r.code == 0 || !strings.Contains(r.err, "no kaiten.yml") {
		t.Errorf("up without a project: %s", r.err)
	}
}

func TestVFSCommands(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	os.MkdirAll(filepath.Join(src, "etc"), 0o755)
	os.WriteFile(filepath.Join(src, "etc/conf"), []byte("v1"), 0o644)
	repo := filepath.Join(dir, "repo")
	ok(t, "vfs", "--repo", repo, "import", src)
	ok(t, "vfs", "--repo", repo, "import", src)
	snaps := strings.Fields(strings.ReplaceAll(ok(t, "vfs", "--repo", repo, "snapshots"), "<-", ""))
	if len(snaps) < 3 || !strings.Contains(ok(t, "vfs", "--repo", repo, "log"), "*") {
		t.Fatalf("snapshots %v", snaps)
	}
	var first string
	for _, s := range snaps {
		if len(s) == 32 {
			first = s
		}
	}
	ok(t, "vfs", "--repo", repo, "checkout", first)
	ok(t, "vfs", "--repo", repo, "gc")
	if r := k(t, "", "vfs", "--repo", repo, "checkout", "nope"); r.code == 0 {
		t.Error("checked out a missing snapshot")
	}
}

func TestLimitsAndPause(t *testing.T) {
	setup(t)
	r := k(t, "", "run", "-d", "--init", "--name", "lim", "--network", "none", "-m", "64m", "--pids-limit", "32", image, "sleep", "600")
	if r.code != 0 {
		t.Skip("resource limits need a systemd user session:", r.err)
	}
	defer k(t, "", "rm", "-f", "lim")
	if out := ok(t, "exec", "lim", "cat", "/sys/fs/cgroup/pids.max"); strings.TrimSpace(out) != "32" {
		t.Errorf("pids.max = %q", out)
	}
	if !strings.Contains(ok(t, "stats", "--no-stream"), "lim") {
		t.Error("stats misses the container")
	}
	ok(t, "pause", "lim")
	if !strings.Contains(ok(t, "ps"), "Paused") {
		t.Error("ps does not show Paused")
	}
	ok(t, "unpause", "lim")
	if out := ok(t, "exec", "lim", "echo", "alive"); out != "alive\n" {
		t.Errorf("after unpause: %q", out)
	}
}

func TestTTY(t *testing.T) {
	setup(t)
	script, err := exec.LookPath("script")
	if err != nil {
		t.Skip("script(1) not available to provide a terminal")
	}
	cmd := exec.Command(script, "-qec", bin+" run --rm -t --network none "+image+" sh -c 'tty; echo TERM=$TERM'", "/dev/null")
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	s := strings.ReplaceAll(string(out), "\r", "")
	if !strings.Contains(s, "/dev/pts/0") || !strings.Contains(s, "TERM=xterm") {
		t.Errorf("tty output %q", s)
	}
}
