// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestServiceNetworks(t *testing.T) {
	setup(t)
	if _, err := exec.LookPath("pasta"); err != nil {
		t.Skip("needs pasta")
	}
	dir := t.TempDir()
	svc := func(name, nets, extra string) string {
		return "  " + name + ":\n    image: " + image + "\n    init: true\n    networks: " + nets + "\n" + extra +
			"    command: [sh, -c, 'while true; do nc -l -p 80 -e echo " + name + "; done']\n"
	}
	os.WriteFile(filepath.Join(dir, "kaiten.yml"), []byte("name: e2enet\nservices:\n"+
		svc("a", "[front]", "    ports: [\"127.0.0.1:18320:80\"]\n")+svc("b", "[front, back]", "")+svc("c", "[back]", "")), 0o644)
	if r := inDir(t, dir, "up", "-d"); r.code != 0 {
		t.Fatalf("up: %s %s", r.out, r.err)
	}
	defer inDir(t, dir, "down")

	reach := func(from, to string) bool {
		r := k(t, "", "exec", "e2enet-"+from, "sh", "-c", "nc -w1 "+to+" 80 </dev/null")
		return strings.Contains(r.out, strings.TrimPrefix(to, "e2enet-"))
	}
	eventually(t, "a to reach b by name", func() bool { return reach("a", "b") })
	eventually(t, "c to reach b by name", func() bool { return reach("c", "b") })
	if r := k(t, "", "exec", "e2enet-a", "sh", "-c", "nc -w1 c 80 </dev/null; nc -w1 10.89.0.3 80 </dev/null"); strings.Contains(r.out, "c") {
		t.Errorf("a reached c across networks: %q", r.out)
	}
	eventually(t, "the published port of a", func() bool {
		conn, err := net.Dial("tcp", "127.0.0.1:18320")
		if err != nil {
			return false
		}
		defer conn.Close()
		b, _ := io.ReadAll(conn)
		return strings.TrimSpace(string(b)) == "a"
	})
}

func TestNetworkCreate(t *testing.T) {
	setup(t)
	if _, err := exec.LookPath("pasta"); err != nil {
		t.Skip("needs pasta")
	}
	ok(t, "network", "create", "--label", "team=a", "front")
	ok(t, "network", "create", "back")
	if r := k(t, "", "network", "create", "front"); r.code == 0 {
		t.Error("created the same network twice")
	}
	defer k(t, "", "rm", "-f", "n1", "n2", "n3")
	serve := func(name, net string) {
		ok(t, "run", "-d", "--name", name, "--network", net, image, "sh", "-c", "while true; do nc -l -p 80 -e echo "+name+"; done")
	}
	serve("n1", "front")
	serve("n2", "front")
	serve("n3", "back")
	reach := func(from, to string) string {
		return k(t, "", "exec", from, "sh", "-c", "nc -w1 "+to+" 80 </dev/null").out
	}
	eventually(t, "n2 to reach n1 by name", func() bool { return strings.Contains(reach("n2", "n1"), "n1") })
	eventually(t, "n1 to reach n2, which started later", func() bool { return strings.Contains(reach("n1", "n2"), "n2") })
	ip := strings.TrimSpace(ok(t, "exec", "n1", "sh", "-c", "grep -w n1 /etc/hosts | tail -1 | cut -f1"))
	if !strings.HasPrefix(ip, "10.90.") {
		t.Fatalf("n1 address %q", ip)
	}
	if out := reach("n3", ip); strings.Contains(out, "n1") {
		t.Errorf("n3 on another network reached n1: %q", out)
	}
	if out := ok(t, "network", "ls", "--format", "{{.Name}} {{.Labels}}"); !strings.Contains(out, "front team=a") || !strings.Contains(out, "back ") {
		t.Errorf("network ls: %q", out)
	}
	if out := ok(t, "network", "inspect", "front"); !strings.Contains(out, `"n1"`) || !strings.Contains(out, ip+"/24") {
		t.Errorf("network inspect: %s", out)
	}
	if r := k(t, "", "network", "rm", "front"); r.code == 0 || !strings.Contains(r.err, "used by container") {
		t.Errorf("removed a network in use: %d %s", r.code, r.err)
	}
	ok(t, "rm", "-f", "n1", "n2", "n3")
	ok(t, "network", "rm", "front")
	ok(t, "network", "prune", "-f")
	if out := ok(t, "network", "ls", "-q"); out != "" {
		t.Errorf("networks left: %q", out)
	}
	if r := k(t, "", "network", "create", "host"); r.code == 0 {
		t.Error("created a network with a reserved name")
	}
}
