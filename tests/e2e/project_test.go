// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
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
	if r := inDir(t, dir, "build"); r.code != 0 || !strings.Contains(r.err, "◍ reused") {
		t.Errorf("rebuild did not use the cache: %s", r.out)
	}
	if strings.Contains(ok(t, "run", "--rm", "--network", "none", "e2eb-app:latest", "ls", "/cache"), "stamp") {
		t.Error("cache directory content leaked into the image")
	}

	os.WriteFile(filepath.Join(dir, "kaiten.yml"), []byte("images:\n  bad:\n    from: "+image+"\n    steps:\n      - run: exit 4\n"), 0o644)
	if r := inDir(t, dir, "build"); r.code == 0 || !strings.Contains(r.err, "exited with code 4") {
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
	if r := k(t, "", "build", "-t", "e2edf:1", "--build-arg", "MSG=from-arg", dir); r.code != 0 || !strings.Contains(r.err, "[2/2] COPY --from=build /artifact /artifact") || !strings.Contains(r.err, "steps, 2 reused") {
		t.Errorf("unchanged rebuild did not reuse the RUN and the COPY --from:\n%s", r.err)
	}
	k(t, "", "build", "-t", "e2edf:1", "--build-arg", "MSG=changed", dir)
	if out := ok(t, "run", "--rm", "--network", "none", "e2edf:1"); out != "changed\nyes\n" {
		t.Errorf("COPY --from reused a stale stage: %q", out)
	}
}

func TestDockerfileCacheMount(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(`FROM `+image+`
RUN --mount=type=cache,target=/var/cache/e2e echo x >> /var/cache/e2e/runs && wc -l < /var/cache/e2e/runs > /runs
CMD ["cat", "/runs"]
`), 0o644)
	for _, want := range []string{"1", "2"} {
		if r := k(t, "", "build", "--no-cache", "-t", "e2emount:1", dir); r.code != 0 {
			t.Fatalf("build: %s %s", r.out, r.err)
		}
		if out := strings.TrimSpace(ok(t, "run", "--rm", "--network", "none", "e2emount:1")); out != want {
			t.Errorf("cache mount run count %q, want %s", out, want)
		}
	}
	if out := ok(t, "run", "--rm", "--network", "none", "e2emount:1", "ls", "/var/cache/e2e"); strings.Contains(out, "runs") {
		t.Error("cache mount content leaked into the image")
	}
}

func TestParallelStages(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	meet := fmt.Sprintf("/var/cache/meet%d", time.Now().UnixNano())
	wait := func(mine, other string) string {
		return fmt.Sprintf(`RUN --mount=type=cache,target=%s touch %s/%s && for i in $(seq 100); do [ -f %s/%s ] && exit 0; sleep 0.1; done; exit 1`, meet, meet, mine, meet, other)
	}
	os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(`FROM `+image+` AS left
`+wait("left", "right")+`
RUN echo left > /side
FROM `+image+` AS right
`+wait("right", "left")+`
RUN echo right > /side
FROM `+image+`
COPY --from=left /side /left
COPY --from=right /side /right
CMD ["cat", "/left", "/right"]
`), 0o644)
	if r := k(t, "", "build", "--no-cache", "-t", "e2epar:1", dir); r.code != 0 {
		t.Fatalf("independent stages did not run at the same time: %s", r.err)
	}
	if out := ok(t, "run", "--rm", "--network", "none", "e2epar:1"); out != "left\nright\n" {
		t.Errorf("parallel image ran %q", out)
	}

	os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(`FROM `+image+` AS slow
RUN sleep 60
FROM `+image+` AS broken
RUN exit 3
FROM `+image+`
COPY --from=slow /etc/hostname /a
COPY --from=broken /etc/hostname /b
`), 0o644)
	start := time.Now()
	r := k(t, "", "build", "--no-cache", dir)
	if r.code == 0 || !strings.Contains(r.err, "exited with code 3") || !strings.Contains(r.err, "[slow 2/2] cancelled") {
		t.Errorf("failure did not cancel the slow stage: %s", r.err)
	}
	if time.Since(start) > 30*time.Second {
		t.Errorf("failed build waited %s for the other stage", time.Since(start))
	}
	if out := ok(t, "ps", "-a"); strings.Contains(out, "build") {
		t.Errorf("build containers left behind:\n%s", out)
	}
}

func TestNoCacheSharedSteps(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(`FROM `+image+` AS deps
RUN date +%N > /stamp
RUN cat /stamp > /deps
FROM `+image+` AS app
RUN date +%N > /stamp
COPY --from=deps /deps /deps
`), 0o644)
	if r := k(t, "", "build", "--no-cache", "-t", "e2eshared:1", dir); r.code != 0 {
		t.Fatalf("cold build: %s %s", r.out, r.err)
	}
	r := k(t, "", "build", "-t", "e2eshared:1", dir)
	if r.code != 0 || !strings.Contains(r.err, "steps, 4 reused") {
		t.Errorf("rebuild after --no-cache re-ran steps:\n%s", r.err)
	}
}

func TestPodNetworkRepair(t *testing.T) {
	setup(t)
	if _, err := exec.LookPath("pasta"); err != nil {
		t.Skip("pasta not installed")
	}
	dir := t.TempDir()
	free := func() int {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		return l.Addr().(*net.TCPAddr).Port
	}
	var lastDial error
	reachable := func(port int) bool {
		c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), time.Second)
		if err == nil {
			c.Close()
		}
		lastDial = err
		return err == nil || errors.Is(err, syscall.ECONNRESET)
	}
	write := func(port int) {
		os.WriteFile(filepath.Join(dir, "kaiten.yml"), []byte(fmt.Sprintf(`name: e2enet
services:
  web:
    image: %s
    command: sleep 600
    init: true
    ports: ["127.0.0.1:%d:80"]
`, image, port)), 0o644)
	}
	first, second := free(), free()
	for second == first {
		second = free()
	}
	write(first)
	defer inDir(t, dir, "down")
	if r := inDir(t, dir, "up", "-d"); r.code != 0 || !reachable(first) {
		t.Fatalf("up: %s\ndial: %v", r.err, lastDial)
	}

	data, err := os.ReadFile(filepath.Join(os.Getenv("KAITEN_ROOT"), "pods", "e2enet.pasta.pid"))
	if err != nil {
		t.Fatal(err)
	}
	pid := strings.TrimSpace(string(data))
	exec.Command("kill", pid).Run()
	eventually(t, "pasta to exit", func() bool {
		stat, err := os.ReadFile("/proc/" + pid + "/stat")
		if err != nil {
			return true
		}
		i := strings.LastIndexByte(string(stat), ')')
		return i > 0 && i+2 < len(stat) && (stat[i+2] == 'Z' || stat[i+2] == 'X')
	})
	if reachable(first) {
		t.Fatal("port still forwarded after pasta exited")
	}
	if r := inDir(t, dir, "up", "-d"); r.code != 0 || !strings.Contains(r.err, "pod  network restarted") || !reachable(first) {
		t.Errorf("up did not restart a dead pod network: %s\ndial: %v", r.err, lastDial)
	}

	write(second)
	if r := inDir(t, dir, "up", "-d"); r.code != 0 || !strings.Contains(r.err, "pod  ports updated") || !reachable(second) || reachable(first) {
		t.Errorf("up did not move the forwarded port: %s\ndial: %v", r.err, lastDial)
	}
	if r := inDir(t, dir, "up", "-d"); strings.Contains(r.err, "pod  ") {
		t.Errorf("unchanged up touched the pod: %s", r.err)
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
	if r.code != 0 || !strings.Contains(r.err, "● first  ready") || !strings.Contains(r.err, "● second  started") || !strings.Contains(r.err, "● e2estack is up · 2 services") {
		t.Fatalf("up: %s %s", r.out, r.err)
	}
	ps := ok(t, "ps")
	if !strings.Contains(ps, "e2estack-first") || !strings.Contains(ps, "e2estack-second") {
		t.Errorf("ps after up:\n%s", ps)
	}
	eventually(t, "second to log", func() bool {
		return strings.Contains(k(t, "", "exec", "e2estack-second", "cat", "/store/log").out, "second saw 1")
	})
	if r := inDir(t, dir, "up", "-d"); !strings.Contains(r.err, "◍ first  unchanged") || strings.Contains(r.err, "created") {
		t.Errorf("second up recreated services: %s", r.out)
	}

	if r := inDir(t, dir, "down"); r.code != 0 || !strings.Contains(r.err, "● first  removed") || !strings.Contains(r.err, "e2estack is down · 2 containers removed") {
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
	if !strings.Contains(ok(t, "ps"), "paused") {
		t.Error("ps does not show paused")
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

func TestComposeHealthcheckTimings(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	write := func(test, timings string) {
		os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(`name: e2ehealth
services:
  db:
    image: `+image+`
    command: sh -c "sleep 1.5; touch /tmp/ok; sleep 600"
    init: true
    healthcheck:
      test: `+test+`
`+timings+`
  app:
    image: `+image+`
    command: sleep 600
    init: true
    depends_on:
      db: {condition: service_healthy}
`), 0o644)
	}
	defer inDir(t, dir, "down")

	write(`["CMD-SHELL", "test -f /tmp/ok"]`, "      interval: 200ms\n      retries: 1\n      start_period: 5s")
	if r := inDir(t, dir, "up", "-d"); r.code != 0 || !strings.Contains(r.err, "● db  ready") || !strings.Contains(r.err, "● app  started") {
		t.Fatalf("failures during start_period counted against retries: %s", r.err)
	}
	inDir(t, dir, "down")

	write(`["CMD", "sleep", "30"]`, "      interval: 100ms\n      timeout: 300ms\n      retries: 2")
	start := time.Now()
	r := inDir(t, dir, "up", "-d")
	if r.code == 0 || !strings.Contains(r.err, "service db is unhealthy") || !strings.Contains(r.err, "failed 2 times in a row") {
		t.Fatalf("hanging healthcheck: %s", r.err)
	}
	if took := time.Since(start); took > 8*time.Second {
		t.Errorf("the healthcheck timeout was not enforced: up took %s", took)
	}
	if strings.Contains(ok(t, "ps"), "e2ehealth-app") {
		t.Error("app started although db was unhealthy")
	}
}

func TestComposeTargetAndIdentity(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM "+image+" AS dev\nRUN echo dev > /stage\nFROM "+image+"\nRUN echo prod > /stage\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte("name: e2eid\nservices:\n  web:\n    build: {context: ., target: dev}\n"+
		"    container_name: e2e-custom\n    hostname: box\n    labels: {team: a}\n    init: true\n    command: [sleep, '600']\n"), 0o644)
	if r := inDir(t, dir, "up", "-d"); r.code != 0 {
		t.Fatalf("up: %s %s", r.out, r.err)
	}
	defer inDir(t, dir, "down")
	if out := ok(t, "exec", "e2e-custom", "sh", "-c", "cat /stage; hostname"); strings.Join(strings.Fields(out), " ") != "dev box" {
		t.Errorf("stage and hostname: %q", out)
	}
	if out := ok(t, "ps", "--filter", "label=team=a", "--format", "{{.Names}}"); strings.TrimSpace(out) != "e2e-custom" {
		t.Errorf("label filter: %q", out)
	}
	if r := inDir(t, dir, "down"); r.code != 0 {
		t.Errorf("down: %s", r.err)
	}
	if r := k(t, "", "inspect", "e2e-custom"); r.code == 0 {
		t.Error("down left the named container")
	}
}
