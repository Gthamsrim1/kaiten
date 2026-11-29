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
		{container.State{Status: container.Running, StartedAt: now.Add(-3 * time.Minute)}, "Up 3 minutes"},
		{container.State{Status: container.Paused, StartedAt: now}, "Up 0 seconds (Paused)"},
		{container.State{Status: container.Exited, ExitCode: 137, FinishedAt: now.Add(-2 * time.Hour)}, "Exited (137) 2 hours ago"},
		{container.State{Status: container.Restarting, ExitCode: 1, FinishedAt: now}, "Restarting (1) 0 seconds ago"},
		{container.State{Status: container.Created}, "Created"},
	} {
		if got := status(&container.Container{State: c.s}); got != c.want {
			t.Errorf("status = %q, want %q", got, c.want)
		}
	}
	c := &container.Container{Config: container.Config{Ports: []container.Port{
		{HostPort: 8080, ContainerPort: 80, Proto: "tcp"}, {HostIP: "127.0.0.1", HostPort: 53, ContainerPort: 53, Proto: "udp"}}}}
	if got := ports(c); got != "0.0.0.0:8080->80/tcp, 127.0.0.1:53->53/udp" {
		t.Errorf("ports %q", got)
	}
	if since(now.Add(-72*time.Hour)) != "3 days" {
		t.Errorf("since: %s", since(now.Add(-72*time.Hour)))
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
