// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCpIgnoresSymlinksToTheHost(t *testing.T) {
	setup(t)
	host := t.TempDir()
	secret, src := filepath.Join(host, "secret"), filepath.Join(host, "src")
	os.WriteFile(secret, []byte("original"), 0o644)
	os.MkdirAll(src, 0o755)
	os.WriteFile(filepath.Join(src, "config"), []byte("pwned"), 0o644)
	plant := fmt.Sprintf("mkdir -p /data/src; ln -s %s /data/src/config; ln -s %s /tmp/config; ln -s %s /dirlink", secret, secret, host)
	ok(t, "run", "-d", "--init", "--name", "cpevil", "--network", "none", image, "sh", "-c", plant+"; touch /ready; sleep 600")
	defer k(t, "", "rm", "-f", "cpevil")
	eventually(t, "the symlinks", func() bool { return k(t, "", "exec", "cpevil", "test", "-e", "/ready").code == 0 })
	for _, state := range []string{"running", "stopped"} {
		if state == "stopped" {
			ok(t, "stop", "-t", "0", "cpevil")
		}
		k(t, "", "cp", filepath.Join(src, "config"), "cpevil:/tmp/")
		k(t, "", "cp", src, "cpevil:/data")
		if b, _ := os.ReadFile(secret); string(b) != "original" {
			t.Fatalf("%s: cp wrote through a container symlink to the host: %q", state, b)
		}
		tool := filepath.Join(t.TempDir(), "busybox")
		ok(t, "cp", "cpevil:/bin/busybox", tool)
		if info, err := os.Stat(tool); err != nil || info.Size() == 0 {
			t.Errorf("%s: cp of a file from the image: %v", state, err)
		}
		out := filepath.Join(t.TempDir(), "out")
		k(t, "", "cp", "cpevil:/dirlink/secret", out)
		if b, err := os.ReadFile(out); err == nil {
			t.Fatalf("%s: cp read a host file through a container symlink: %q", state, b)
		}
	}
}

func TestImageSymlinksStayInTheImage(t *testing.T) {
	setup(t)
	victim := t.TempDir()
	file := filepath.Join(victim, "file")
	os.WriteFile(file, []byte("original"), 0o644)
	img := t.TempDir()
	if out, err := exec.Command("cp", "-a", rootfs(t)+"/.", img).CombinedOutput(); err != nil {
		t.Fatalf("copy rootfs: %v %s", err, out)
	}
	os.RemoveAll(filepath.Join(img, "etc"))
	os.Symlink(victim, filepath.Join(img, "etc"))
	os.MkdirAll(filepath.Join(img, "opt"), 0o755)
	os.Symlink(file, filepath.Join(img, "opt", "dev"))
	ok(t, "import", img, "evillinks")
	defer k(t, "", "rmi", "evillinks")
	if out := ok(t, "run", "--rm", "--network", "none", "--device", "/dev/null:/opt/dev:r", "evillinks", "echo", "started"); out != "started\n" {
		t.Errorf("run: %q", out)
	}
	entries, _ := os.ReadDir(victim)
	if b, _ := os.ReadFile(file); len(entries) != 1 || string(b) != "original" {
		t.Errorf("starting the image changed the host: %v, file %q", entries, b)
	}
}

func TestHostLoopbackNeedsHostGateway(t *testing.T) {
	setup(t)
	if _, err := exec.LookPath("pasta"); err != nil {
		t.Skip("pasta not available")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "loopback") }))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	if r := k(t, "", "run", "--rm", "--add-host", "h:host-gateway", image, "wget", "-T", "5", "-qO-", "http://h:"+port); r.out != "loopback" {
		t.Skipf("host-gateway does not reach the host here: %q %q", r.out, r.err)
	}
	r := k(t, "", "run", "--rm", "--add-host", "unused:10.0.0.1", image, "sh", "-c",
		"wget -T 5 -qO- http://$(ip route | awk '/^default/ {print $3; exit}'):"+port)
	if strings.Contains(r.out, "loopback") || r.code == 0 {
		t.Errorf("a container reached a service on the host's loopback: %q", r.out)
	}
}

func TestExecHasNoControllingTerminal(t *testing.T) {
	setup(t)
	if _, err := exec.LookPath("script"); err != nil {
		t.Skip("script not available")
	}
	ok(t, "run", "-d", "--init", "--name", "notty", "--network", "none", image, "sleep", "600")
	defer k(t, "", "rm", "-f", "notty")
	out, _ := exec.Command("script", "-qec", bin+" exec notty sh -c 'if (: </dev/tty) 2>/dev/null; then echo has tty; else echo detached; fi'", "/dev/null").CombinedOutput()
	if !strings.Contains(string(out), "detached") {
		t.Errorf("exec shares the user's terminal with the container: %q", out)
	}
	if r := k(t, "", "exec", "notty", "sh", "-c", "kill -TERM $$"); r.code != 143 {
		t.Errorf("a command killed by SIGTERM exited %d, want 143", r.code)
	}
}

func TestDataRootIsPrivate(t *testing.T) {
	setup(t)
	if info, err := os.Stat(os.Getenv("KAITEN_ROOT")); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("data root: %v %v", info.Mode(), err)
	}
	if out := ok(t, "run", "--rm", "--network", "host", image, "grep", " /sys sysfs", "/proc/mounts"); !strings.Contains(out, " ro,") {
		t.Errorf("/sys is writable on the host network: %q", out)
	}
}
