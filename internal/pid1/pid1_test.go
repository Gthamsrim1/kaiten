// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pid1

import (
	"os"
	goruntime "runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/nstest"
	"github.com/Gthamsrim1/kaiten/internal/passwd"
	"golang.org/x/sys/unix"
)

func TestEnviron(t *testing.T) {
	cfg := container.Config{Env: []string{"PATH=/custom", "A=1"}, Hostname: "h", Tty: true}
	env := environ(cfg, passwd.User{Home: "/root"})
	for _, want := range []string{"PATH=/custom", "A=1", "HOSTNAME=h", "HOME=/root", "TERM=xterm"} {
		if !contains(env, want) {
			t.Errorf("missing %s in %v", want, env)
		}
	}
	if env := environ(container.Config{}, passwd.User{Home: "/"}); lookupEnv(env, "PATH") != defaultPath || lookupEnv(env, "TERM") != "" {
		t.Errorf("defaults: %v", env)
	}
	if v := lookupEnv([]string{"K=1", "K=2"}, "K"); v != "2" {
		t.Errorf("last definition should win, got %q", v)
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func boundingSet(t *testing.T) uint64 {
	data, _ := os.ReadFile("/proc/thread-self/status")
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(line, "CapBnd:"); ok {
			n, err := strconv.ParseUint(strings.TrimSpace(v), 16, 64)
			if err != nil {
				t.Fatal(err)
			}
			return n
		}
	}
	t.Fatal("no CapBnd")
	return 0
}

func has(set uint64, name string) bool { return set&(1<<capNames[name]) != 0 }

func TestDropCaps(t *testing.T) {
	if !nstest.Inside(t, false) {
		return
	}
	goruntime.LockOSThread()
	defer goruntime.UnlockOSThread()
	kept, err := dropCaps([]string{"net_admin"}, []string{"CAP_MKNOD"})
	if err != nil {
		t.Fatal(err)
	}
	set := boundingSet(t)
	for name, want := range map[string]bool{"CHOWN": true, "NET_BIND_SERVICE": true, "NET_ADMIN": true, "MKNOD": false, "SYS_ADMIN": false, "SYS_PTRACE": false} {
		if has(set, name) != want {
			t.Errorf("%s in bounding set = %v, want %v", name, !want, want)
		}
		if kept[name] != want {
			t.Errorf("%s kept = %v, want %v", name, kept[name], want)
		}
	}
	if _, err := dropCaps(nil, []string{"NOT_A_CAP"}); err == nil {
		t.Error("unknown capability accepted")
	}
}

func TestDropAllThenAdd(t *testing.T) {
	if !nstest.Inside(t, false) {
		return
	}
	goruntime.LockOSThread()
	defer goruntime.UnlockOSThread()
	if _, err := dropCaps([]string{"KILL"}, []string{"ALL"}); err != nil {
		t.Fatal(err)
	}
	if set := boundingSet(t); set != 1<<capNames["KILL"] {
		t.Errorf("bounding set %x, want only KILL", set)
	}
}

func TestLoopbackUp(t *testing.T) {
	if !nstest.Inside(t, true) {
		return
	}
	if err := LoopbackUp(); err != nil {
		t.Fatal(err)
	}
	fd, _ := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM, 0)
	defer unix.Close(fd)
	ifr, _ := unix.NewIfreq("lo")
	unix.IoctlIfreq(fd, unix.SIOCGIFFLAGS, ifr)
	if ifr.Uint16()&unix.IFF_UP == 0 {
		t.Error("lo is still down")
	}
}

func TestMaskAndPivot(t *testing.T) {
	if !nstest.Inside(t, false) {
		return
	}
	root := t.TempDir()
	if err := unix.Mount("tmpfs", root, "tmpfs", 0, ""); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(root+"/dev", 0o755)
	os.WriteFile(root+"/dev/null", nil, 0o666)
	unix.Mount("/dev/null", root+"/dev/null", "", unix.MS_BIND, "")
	os.MkdirAll(root+"/proc", 0o555)
	unix.Mount("/proc", root+"/proc", "", unix.MS_BIND|unix.MS_REC, "")
	os.WriteFile(root+"/marker", []byte("inside"), 0o644)
	os.Mkdir(root+"/tmp", 0o1777)

	mask(root+"/proc/kcore", root)
	if b, _ := os.ReadFile(root + "/proc/kcore"); len(b) != 0 {
		t.Error("/proc/kcore not masked")
	}
	if err := pivot(root, false); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile("/marker"); err != nil || string(b) != "inside" {
		t.Errorf("after pivot: %q %v", b, err)
	}
	if _, err := os.Stat("/home"); err == nil {
		t.Error("old root still reachable after pivot")
	}
}
