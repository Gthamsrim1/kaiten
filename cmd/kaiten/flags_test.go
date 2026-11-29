// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
)

func TestParseCombinedAndValueFlags(t *testing.T) {
	f := newRunFlags("run")
	rest := f.parse([]string{"-dit", "-e", "A=1", "--name", "web", "-p", "8080:80", "-v", "data:/d", "nginx", "-g", "daemon off;"})

	if !*f.detach || !*f.interactive || !*f.tty {
		t.Error("combined -dit not expanded")
	}
	if *f.name != "web" || !reflect.DeepEqual([]string(*f.env), []string{"A=1"}) {
		t.Errorf("value flags misparsed: name=%q env=%v", *f.name, *f.env)
	}
	if !reflect.DeepEqual(rest, []string{"nginx", "-g", "daemon off;"}) {
		t.Errorf("positional args = %q; flags after the image belong to the command", rest)
	}
}

func TestStatusAndPorts(t *testing.T) {
	now := time.Now()
	for _, c := range []struct {
		s    container.State
		want string
	}{
		{container.State{Status: container.Running, StartedAt: now.Add(-3 * time.Minute)}, "up 3m"},
		{container.State{Status: container.Paused, StartedAt: now}, "paused"},
		{container.State{Status: container.Exited, ExitCode: 137, FinishedAt: now.Add(-2 * time.Hour)}, "exited 137 · 2h ago"},
		{container.State{Status: container.Exited, FinishedAt: now.Add(-72 * time.Hour)}, "exited · 3d ago"},
		{container.State{Status: container.Restarting, ExitCode: 1, FinishedAt: now}, "restarting · exit 1"},
		{container.State{Status: container.Created}, "created"},
	} {
		if got := state(&container.Container{State: c.s}); got != c.want {
			t.Errorf("state = %q, want %q", got, c.want)
		}
	}
	c := &container.Container{Config: container.Config{Ports: []container.Port{
		{HostPort: 8080, ContainerPort: 80, Proto: "tcp"}, {HostIP: "127.0.0.1", HostPort: 53, ContainerPort: 53, Proto: "udp"}}}}
	if got := portList(c); got != "0.0.0.0:8080 → 80, 127.0.0.1:53 → 53/udp" {
		t.Errorf("ports %q", got)
	}
	if ago(now.Add(-45*time.Second)) != "45s" {
		t.Errorf("ago: %s", ago(now.Add(-45*time.Second)))
	}
}

func TestTable(t *testing.T) {
	if width("\x1b[2mab\x1b[0mc") != 3 {
		t.Error("width counts escape codes")
	}
	if plural(1, "it", "them") != "it" || plural(2, "it", "them") != "them" {
		t.Error("plural")
	}
}

func TestDefaultFileAndDir(t *testing.T) {
	dir := t.TempDir()
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	os.Chdir(dir)
	os.WriteFile("kaiten.yaml", nil, 0o644)
	if defaultFile("") != "kaiten.yaml" || defaultFile("x.yml") != "x.yml" {
		t.Error("defaultFile")
	}
	if !isDir(dir) || isDir("kaiten.yaml") || isDir("missing") {
		t.Error("isDir")
	}
}
