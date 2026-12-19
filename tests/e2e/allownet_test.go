// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAllowNetBlocks(t *testing.T) {
	setup(t)
	defer k(t, "", "rm", "-f", "an1")
	ln, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "host-secret") }))
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	host = strings.ToLower(host)
	urls := []string{"http://" + host + ":" + port, "http://127.0.0.1:" + port, "http://1.1.1.1", "http://blocked.example.com"}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() {
			urls = append(urls, "http://"+n.IP.String()+":"+port)
		}
	}
	r := k(t, "", "run", "--name", "an1", "--allow-net", host+":"+port, image, "sh", "-c",
		"tail -n +3 /proc/net/dev | cut -d: -f1; tail -n +2 /proc/net/route; for u in "+strings.Join(urls, " ")+"; do wget -T 5 -qO- $u 2>/dev/null && echo reached $u; done; echo end")
	if strings.Join(strings.Fields(r.out), " ") != "lo end" {
		t.Errorf("the container has more than loopback, or reached something: %q %s", r.out, r.err)
	}
	logs := ok(t, "logs", "-t", "an1")
	if ips, err := net.LookupHost(host); err == nil && len(ips) > 0 && !strings.Contains(logs, "is this computer or a private network") {
		t.Errorf("the refusal is not in the log:\n%s", logs)
	}
}

func TestAllowNetConflicts(t *testing.T) {
	setup(t)
	for _, extra := range [][]string{{"--network", "host"}, {"-p", "18080:80"}, {"--add-host", "h:host-gateway"}} {
		args := append([]string{"run", "--rm", "--allow-net", "example.com"}, extra...)
		if r := k(t, "", append(args, image, "true")...); r.code == 0 || !strings.Contains(r.err, "cannot be combined") {
			t.Errorf("%v: %d %q", extra, r.code, r.err)
		}
	}
}

func TestAllowNetReaches(t *testing.T) {
	setup(t)
	conn, err := net.DialTimeout("tcp", "example.com:80", 5*time.Second)
	if err != nil {
		t.Skip("needs the internet:", err)
	}
	conn.Close()
	defer k(t, "", "rm", "-f", "an2")
	ok(t, "run", "-d", "--init", "--name", "an2", "--allow-net", "example.com:80", image, "sleep", "600")
	fetch := func() {
		t.Helper()
		if out := ok(t, "exec", "an2", "wget", "-T", "20", "-qO-", "http://example.com"); !strings.Contains(out, "Example Domain") {
			t.Errorf("example.com: %q", out)
		}
		if r := k(t, "", "exec", "an2", "nc", "-w", "3", "example.com", "443"); r.code == 0 {
			t.Error("port 443 is open, only 80 was allowed")
		}
	}
	fetch()
	ok(t, "restart", "an2")
	fetch()
}

func TestAllowNetInProject(t *testing.T) {
	setup(t)
	if _, err := exec.LookPath("pasta"); err != nil {
		t.Skip("needs pasta")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "kaiten.yml"), []byte("name: e2ean\nservices:\n"+
		"  db:\n    image: "+image+"\n    init: true\n    command: [sh, -c, 'while true; do nc -l -p 80 -e echo from-db; done']\n"+
		"  agent:\n    image: "+image+"\n    init: true\n    allow_net: [example.com]\n    cap_add: [NET_ADMIN]\n    command: [sleep, '600']\n"), 0o644)
	if r := inDir(t, dir, "up", "-d"); r.code != 0 {
		t.Fatalf("up: %s %s", r.out, r.err)
	}
	defer inDir(t, dir, "down")
	eventually(t, "the agent to reach db", func() bool {
		return strings.Contains(k(t, "", "exec", "e2ean-agent", "sh", "-c", "nc -w1 db 80 </dev/null").out, "from-db")
	})
	if out := ok(t, "exec", "e2ean-agent", "sh", "-c", "tail -n +2 /proc/net/route | cut -f2"); strings.Contains(out, "00000000") {
		t.Errorf("the agent has a default route: %q", out)
	}
	fwd := "cat /proc/sys/net/ipv4/ip_forward"
	if out := ok(t, "exec", "e2ean-db", "sh", "-c", fwd); strings.TrimSpace(out) != "0" {
		t.Errorf("db forwards packets: %q", out)
	}
	script := "ip route add default via $(grep -w db /etc/hosts | cut -f1); wget -T 4 -qO- http://1.1.1.1 && echo escaped"
	if r := k(t, "", "exec", "e2ean-agent", "sh", "-c", script); strings.Contains(r.out, "escaped") {
		t.Error("the agent reached the internet through db")
	}
}
