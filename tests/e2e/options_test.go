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

func TestRunDeveloperOptions(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "f"), []byte("bound"), 0o644)
	out := ok(t, "run", "--rm", "--network", "none", "--shm-size", "8m", "--sysctl", "net.core.somaxconn=77", "--sysctl", "kernel.shmmni=99",
		"--mount", "type=bind,source="+dir+",target=/b,readonly", "--mount", "type=tmpfs,target=/t,tmpfs-size=3m", image, "sh", "-c",
		"cat /b/f; echo; touch /b/x 2>/dev/null || echo read-only; df -k /dev/shm /t | awk 'NR>1{print $2}'; cat /proc/sys/net/core/somaxconn /proc/sys/kernel/shmmni; echo 5 2>/dev/null > /proc/sys/net/core/somaxconn || echo locked")
	if out != "bound\nread-only\n8192\n3072\n77\n99\nlocked\n" {
		t.Errorf("options: %q", out)
	}
	if out := ok(t, "run", "--rm", "--network", "none", image, "sh", "-c", "df -k /dev/shm | awk 'NR>1{print $2}'"); out != "65536\n" {
		t.Errorf("default /dev/shm: %q", out)
	}
	if r := k(t, "", "run", "--rm", "--network", "host", "--sysctl", "net.core.somaxconn=77", image, "true"); r.code == 0 {
		t.Error("a net sysctl was accepted on the host's network")
	}
	if !multiUID() {
		return
	}
	for _, args := range [][]string{{}, {"--init"}, {"-u", "1000"}} {
		args = append(append([]string{"run", "--rm", "--network", "none", "--group-add", "4321"}, args...), image, "id", "-G")
		if out := ok(t, args...); !strings.Contains(" "+strings.TrimSpace(out)+" ", " 4321 ") {
			t.Errorf("%v: groups %q", args, out)
		}
	}
	ok(t, "run", "-d", "--init", "--name", "grp", "--network", "none", "--group-add", "4321", image, "sleep", "600")
	defer k(t, "", "rm", "-f", "grp")
	if out := ok(t, "exec", "-u", "1000", "grp", "id", "-G"); !strings.Contains(out, "4321") {
		t.Errorf("exec groups %q", out)
	}
}

func TestComposeDeveloperKeys(t *testing.T) {
	ownRoot(t)
	if _, err := exec.LookPath("pasta"); err != nil {
		t.Skip("needs pasta")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "from-host") }))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	direct := k(t, "", "run", "--rm", "--add-host", "h:host-gateway", image, "wget", "-T", "5", "-qO-", "http://h:"+port)

	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "pw.txt"), []byte("hunter2"), 0o600)
	compose := `name: keys
services:
  app:
    image: ` + image + `
    init: true
    command: sleep 600
    extra_hosts: ["h:host-gateway", "fixed=10.1.2.3"]
    cap_add: [NET_ADMIN]
    shm_size: 5m
    sysctls: {net.core.somaxconn: 55}
    secrets: [pw, {source: pw, target: /etc/other}]
secrets:
  pw: {file: ./pw.txt}
`
	path := filepath.Join(dir, "compose.yml")
	os.WriteFile(path, []byte(compose), 0o644)
	r := inDir(t, dir, "up", "-d")
	if r.code != 0 || strings.Contains(r.err+r.out, "ignored") {
		t.Fatalf("up: %d %s%s", r.code, r.out, r.err)
	}
	out := ok(t, "exec", "keys-app", "sh", "-c", "cat /run/secrets/pw /etc/other; echo; grep -w fixed /etc/hosts; cat /proc/sys/net/core/somaxconn; df -k /dev/shm | awk 'NR>1{print $2}'; ip link add dummy0 type dummy 2>/dev/null; ip link set lo down && ip link set lo up && echo admin; echo x 2>/dev/null > /run/secrets/pw || echo read-only")
	if out != "hunter2hunter2\n10.1.2.3\tfixed\n55\n5120\nadmin\nread-only\n" {
		t.Errorf("inside the service: %q", out)
	}
	if direct.out == "from-host" {
		if out := ok(t, "exec", "keys-app", "wget", "-T", "5", "-qO-", "http://h:"+port); out != "from-host" {
			t.Errorf("host-gateway in a project: %q", out)
		}
		os.WriteFile(path, []byte(strings.Replace(compose, `"h:host-gateway", `, "", 1)), 0o644)
		if r := inDir(t, dir, "up", "-d"); r.code != 0 {
			t.Fatalf("up without host-gateway: %s", r.err)
		}
		if r := k(t, "", "exec", "keys-app", "sh", "-c", "wget -T 5 -qO- http://$(ip route | awk '/^default/ {print $3; exit}'):"+port); r.code == 0 {
			t.Error("the host stayed reachable after host-gateway was removed")
		}
	}
	os.Remove(filepath.Join(dir, "pw.txt"))
	if r := inDir(t, dir, "up", "-d"); r.code == 0 || !strings.Contains(r.err+r.out, "secret pw") {
		t.Errorf("missing secret file: %d %s%s", r.code, r.out, r.err)
	}
	if exists(filepath.Join(dir, "pw.txt")) {
		t.Error("a missing secret file was created as a directory")
	}
	if r := inDir(t, dir, "down"); r.code != 0 {
		t.Errorf("down: %s", r.err)
	}
}
