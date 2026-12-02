// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"os"
	"os/user"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/nstest"
	"golang.org/x/sys/unix"
)

func TestSubRange(t *testing.T) {
	f := filepath.Join(t.TempDir(), "subuid")
	me, _ := user.Current()
	os.WriteFile(f, []byte("other:1:2\n"+me.Username+":100000:65536\n"), 0o644)
	if r, ok := subRange(f, os.Getuid()); !ok || r != [2]string{"100000", "65536"} {
		t.Errorf("by name: %v %v", r, ok)
	}
	os.WriteFile(f, []byte(strconv.Itoa(os.Getuid())+":200000:1000\n"), 0o644)
	if r, ok := subRange(f, os.Getuid()); !ok || r[0] != "200000" {
		t.Errorf("by uid: %v %v", r, ok)
	}
	if _, ok := subRange(filepath.Join(t.TempDir(), "none"), 0); ok {
		t.Error("missing file matched")
	}
}

func TestParseSignal(t *testing.T) {
	for in, want := range map[string]syscall.Signal{"": syscall.SIGTERM, "SIGINT": syscall.SIGINT, "quit": syscall.SIGQUIT, "9": syscall.SIGKILL, "HUP": syscall.SIGHUP, "bogus": syscall.SIGTERM} {
		if got := ParseSignal(in); got != want {
			t.Errorf("%q = %v", in, got)
		}
	}
}

func TestPortArgs(t *testing.T) {
	got := portArgs([]container.Port{
		{HostPort: 8080, ContainerPort: 80, Proto: "tcp"},
		{HostIP: "127.0.0.1", HostPort: 5433, ContainerPort: 5432, Proto: "tcp"},
		{HostIP: "127.0.0.1", HostPort: 8025, ContainerPort: 8025, Proto: "tcp"},
		{HostPort: 53, ContainerPort: 53, Proto: "udp"},
		{HostIP: "::", HostPort: 8080, ContainerPort: 80, Proto: "tcp"},
	})
	want := []string{"-t", "0.0.0.0/8080:80", "-t", "127.0.0.1/5433:5432", "-t", "127.0.0.1/8025:8025", "-t", "::/8080:80", "-u", "0.0.0.0/53:53"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("args %q", got)
	}
	if got := portArgs(nil); !reflect.DeepEqual(got, []string{"-t", "none", "-u", "none"}) {
		t.Errorf("no ports: %q", got)
	}
}

func TestNotRunningErrors(t *testing.T) {
	c := &container.Container{Name: "x", State: container.State{Status: container.Exited}}
	for name, err := range map[string]error{
		"kill":    Kill(c, syscall.SIGTERM),
		"pause":   Pause(c),
		"unpause": Unpause(c),
	} {
		if err == nil || !strings.Contains(err.Error(), "not running") {
			t.Errorf("%s on a stopped container: %v", name, err)
		}
	}
	if _, err := CgroupDir(c); err == nil {
		t.Error("cgroup of a stopped container")
	}
	if _, err := Exec(c, ExecOptions{Cmd: []string{"true"}}); err == nil {
		t.Error("exec into a stopped container")
	}
	if err := Stop(c, 0); err != nil {
		t.Errorf("stopping a stopped container must be a no-op: %v", err)
	}
	if _, err := Start(&container.Container{Name: "y", State: container.State{Status: container.Running}}, false); err == nil {
		t.Error("started a running container")
	}
}

func TestRemoveTree(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "c")
	os.MkdirAll(filepath.Join(dir, "a/b"), 0o755)
	if err := RemoveTree(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("tree not removed")
	}
}

func TestRemoveTreeRefusesMounts(t *testing.T) {
	if !nstest.Inside(t, false) {
		return
	}
	dir := t.TempDir()
	vol := t.TempDir()
	os.WriteFile(filepath.Join(vol, "precious"), []byte("data"), 0o644)
	target := filepath.Join(dir, "rootfs/data")
	os.MkdirAll(target, 0o755)
	if err := unix.Mount(vol, target, "", unix.MS_BIND, ""); err != nil {
		t.Fatal(err)
	}
	defer unix.Unmount(target, unix.MNT_DETACH)
	if err := RemoveTree(dir); err == nil || !strings.Contains(err.Error(), "still mounted") {
		t.Fatalf("removed a tree with a mount inside: %v", err)
	}
	if _, err := os.Stat(filepath.Join(vol, "precious")); err != nil {
		t.Fatal("volume data was deleted")
	}
}
