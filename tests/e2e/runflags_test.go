// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunDevicesUlimitsAndHostGateway(t *testing.T) {
	setup(t)
	if out := ok(t, "run", "--rm", "--network", "none", "--ulimit", "nofile=256:512", image, "sh", "-c", "ulimit -n; ulimit -Hn"); out != "256\n512\n" {
		t.Errorf("ulimit nofile = %q", out)
	}
	if r := k(t, "", "run", "--rm", "--network", "none", "--ulimit", "nofile=10:99999999", image, "true"); r.code == 0 || !strings.Contains(r.err, "hard limit") {
		t.Errorf("raising the hard limit: code %d %q", r.code, r.err)
	}
	if out := ok(t, "run", "--rm", "--network", "none", "--device", "/dev/full:/dev/mydisk:r", image, "sh", "-c",
		"test -c /dev/mydisk && head -c 3 /dev/mydisk | od -An -tx1; echo x > /dev/mydisk || echo denied"); !strings.Contains(out, "00 00 00") || !strings.Contains(out, "denied") {
		t.Errorf("read-only device: %q", out)
	}
	if r := k(t, "", "run", "--rm", "--network", "none", "-v", "data:/d:rox", image, "true"); r.code == 0 {
		t.Error("unknown volume option accepted")
	}
	if out := ok(t, "run", "--rm", "--network", "host", "--add-host", "host.docker.internal:host-gateway", image, "grep", "host.docker.internal", "/etc/hosts"); !strings.HasPrefix(out, "127.0.0.1") {
		t.Errorf("host-gateway on host network: %q", out)
	}
}

func TestRunNetworkContainer(t *testing.T) {
	setup(t)
	if _, err := exec.LookPath("pasta"); err != nil {
		t.Skip("needs pasta")
	}
	ok(t, "run", "-d", "--name", "netowner", image, "nc", "-ll", "-p", "7777", "-e", "echo", "hello")
	defer k(t, "", "rm", "-f", "netowner", "netguest")
	if r := k(t, "", "run", "--name", "netguest", "--network", "container:netowner", "-p", "80:80", image, "true"); r.code == 0 {
		t.Error("publishing ports on a shared network was accepted")
	}
	var last result
	defer func() {
		if t.Failed() {
			t.Logf("last attempt: %d %q %q\nowner logs: %s", last.code, last.out, last.err, k(t, "", "logs", "netowner").err)
		}
	}()
	eventually(t, "the listener", func() bool {
		last = k(t, "", "run", "--rm", "--network", "container:netowner", image, "sh", "-c", "nc 127.0.0.1 7777 </dev/null")
		return strings.Contains(last.out, "hello")
	})
	if out := ok(t, "inspect", "-f", "{{.HostConfig.NetworkMode}}", "netowner"); out == "" {
		t.Error("no network mode")
	}
}

func TestExecOptionsAndTop(t *testing.T) {
	setup(t)
	ok(t, "run", "-d", "--init", "--name", "execopts", "--network", "none", image, "sleep", "600")
	defer k(t, "", "rm", "-f", "execopts")
	envFile := filepath.Join(t.TempDir(), "env")
	os.WriteFile(envFile, []byte("A=1\n# comment\nB=two\n"), 0o644)
	if out := ok(t, "exec", "--env-file", envFile, "-e", "B=three", "execopts", "sh", "-c", "echo $A $B"); out != "1 three\n" {
		t.Errorf("exec --env-file = %q", out)
	}
	caps := func(extra ...string) string {
		out := ok(t, append(append([]string{"exec"}, extra...), "execopts", "grep", "CapEff", "/proc/self/status")...)
		return strings.TrimSpace(strings.TrimPrefix(out, "CapEff:"))
	}
	if plain, priv := caps(), caps("--privileged"); plain == priv || !strings.HasSuffix(priv, "ffffffff") {
		t.Errorf("exec --privileged capabilities %s, plain %s", priv, plain)
	}
	top := ok(t, "top", "execopts", "-o", "pid,comm")
	if lines := strings.Split(strings.TrimSpace(top), "\n"); len(lines) != 3 || !strings.Contains(top, "sleep") {
		t.Errorf("top:\n%s", top)
	}
}

func TestPortShowsHostAddress(t *testing.T) {
	setup(t)
	if _, err := exec.LookPath("pasta"); err != nil {
		t.Skip("needs pasta")
	}
	ok(t, "create", "--name", "ports", "-p", "127.0.0.1:18080:80", "-p", "18081:81/udp", image, "true")
	defer k(t, "", "rm", "-f", "ports")
	if out := ok(t, "port", "ports"); out != "80/tcp -> 127.0.0.1:18080\n81/udp -> 0.0.0.0:18081\n" {
		t.Errorf("port = %q", out)
	}
	if out := ok(t, "port", "ports", "80"); out != "127.0.0.1:18080\n" {
		t.Errorf("port 80 = %q", out)
	}
	if r := k(t, "", "port", "ports", "81/tcp"); r.code == 0 {
		t.Error("port 81/tcp matched a udp port")
	}
}

func TestPortIsFreeAfterRemove(t *testing.T) {
	setup(t)
	if _, err := exec.LookPath("pasta"); err != nil {
		t.Skip("needs pasta")
	}
	for i := range 4 {
		if r := k(t, "", "run", "-d", "--name", "reuse", "-p", "127.0.0.1:18095:80", image, "sleep", "600"); r.code != 0 {
			t.Fatalf("run %d right after rm -f: %s", i, r.err)
		}
		ok(t, "rm", "-f", "reuse")
	}
}

func TestExposedPortsForwardOnLoopback(t *testing.T) {
	setup(t)
	if _, err := exec.LookPath("pasta"); err != nil {
		t.Skip("needs pasta")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM "+image+"\nEXPOSE 18097\nCMD [\"nc\", \"-ll\", \"-p\", \"18097\", \"-e\", \"echo\", \"exposed\"]\n"), 0o644)
	if r := k(t, "", "build", "-t", "e2eexpose:1", dir); r.code != 0 {
		t.Fatalf("build: %s", r.err)
	}
	ok(t, "run", "-d", "--name", "expose1", "e2eexpose:1")
	defer k(t, "", "rm", "-f", "expose1", "expose2", "expose3")
	if out := ok(t, "port", "expose1"); out != "18097/tcp -> 127.0.0.1:18097\n" {
		t.Fatalf("port = %q", out)
	}
	var last string
	defer func() {
		if t.Failed() {
			logs := k(t, "", "logs", "expose1")
			t.Logf("last attempt: %s\ncontainer logs: %q %q", last, logs.out, logs.err)
		}
	}()
	eventually(t, "the exposed port to answer", func() bool {
		conn, err := net.Dial("tcp", "127.0.0.1:18097")
		if err != nil {
			last = err.Error()
			return false
		}
		defer conn.Close()
		b, err := io.ReadAll(conn)
		last = fmt.Sprintf("read %q, %v", b, err)
		return strings.Contains(string(b), "exposed")
	})
	if r := k(t, "", "run", "-d", "--name", "expose2", "e2eexpose:1"); r.code != 0 || !strings.Contains(r.err, "already in use") {
		t.Errorf("second container on a taken port: %d %q", r.code, r.err)
	}
	if out := ok(t, "port", "expose2"); out != "" {
		t.Errorf("taken port forwarded anyway: %q", out)
	}
	ok(t, "run", "-d", "--name", "expose3", "--network", "none", "e2eexpose:1")
	if out := ok(t, "port", "expose3"); out != "" {
		t.Errorf("--network none forwarded %q", out)
	}
}

func TestHealthChecksRunContinuously(t *testing.T) {
	setup(t)
	ok(t, "run", "-d", "--name", "hc", "--network", "none", "--health-cmd", "test ! -e /tmp/sick", "--health-interval", "100ms",
		"--health-retries", "2", image, "sleep", "600")
	defer k(t, "", "rm", "-f", "hc", "hc2", "hc3")
	eventually(t, "healthy", func() bool { return ok(t, "inspect", "-f", "{{.State.Health.Status}}", "hc") == "healthy\n" })
	if s := ok(t, "ps", "--filter", "name=hc", "--format", "{{.Status}}"); !strings.Contains(s, "(healthy)") {
		t.Errorf("ps status %q", s)
	}
	ok(t, "exec", "hc", "touch", "/tmp/sick")
	eventually(t, "unhealthy", func() bool { return ok(t, "inspect", "-f", "{{.State.Health.Status}}", "hc") == "unhealthy\n" })
	if out := ok(t, "ps", "--filter", "health=unhealthy", "--format", "{{.Names}}"); out != "hc\n" {
		t.Errorf("health filter: %q", out)
	}
	ok(t, "exec", "hc", "rm", "/tmp/sick")
	eventually(t, "healthy again", func() bool { return ok(t, "inspect", "-f", "{{.State.Health.Status}}", "hc") == "healthy\n" })

	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM "+image+"\nHEALTHCHECK --interval=100ms CMD true\nCMD [\"sleep\", \"600\"]\n"), 0o644)
	if r := k(t, "", "build", "-t", "e2ehc:1", dir); r.code != 0 {
		t.Fatalf("build: %s", r.err)
	}
	ok(t, "run", "-d", "--name", "hc2", "--network", "none", "e2ehc:1")
	eventually(t, "image healthcheck", func() bool { return ok(t, "inspect", "-f", "{{.State.Health.Status}}", "hc2") == "healthy\n" })
	ok(t, "run", "-d", "--name", "hc3", "--network", "none", "--no-healthcheck", "e2ehc:1")
	if out := ok(t, "inspect", "-f", "{{.State.Health}}", "hc3"); out != "<nil>\n" {
		t.Errorf("--no-healthcheck: %q", out)
	}
}
