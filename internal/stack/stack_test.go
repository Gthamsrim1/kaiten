// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package stack

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/project"
)

func load(t *testing.T, yml string) *Stack {
	t.Helper()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "kaiten.yml"), []byte(yml), 0o644)
	os.WriteFile(filepath.Join(dir, "api.env"), []byte("FROM_FILE=1\n"), 0o644)
	f, err := project.Load(filepath.Join(dir, "kaiten.yml"))
	if err != nil {
		t.Fatal(err)
	}
	return &Stack{File: f, Out: io.Discard}
}

const sample = `
name: shop
services:
  db:
    image: postgres
  api:
    image: python
    entrypoint: [python]
    command: app.py --port 8000
    env: {B: "2", A: "1"}
    env_file: api.env
    ports: ["8000:8000"]
    volumes: [data:/data, ./src:/app:ro]
    tmpfs: [/tmp]
    user: "1000"
    workdir: /app
    memory: 256m
    cpus: 0.5
    restart: on-failure
    read_only: true
    init: true
`

func TestConfig(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	s := load(t, sample)
	img := &image.Image{ID: "sha256:abc", Config: image.Config{Env: []string{"PATH=/bin", "A=image"}, Cmd: []string{"python3"}, WorkingDir: "/", StopSignal: "SIGINT"}}

	cfg, err := s.config("api", s.File.Services["api"], img, "pod")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cfg.Cmd, []string{"python", "app.py", "--port", "8000"}) {
		t.Errorf("cmd %v", cfg.Cmd)
	}
	if !reflect.DeepEqual(cfg.Env, []string{"PATH=/bin", "A=1", "FROM_FILE=1", "B=2"}) {
		t.Errorf("env %v", cfg.Env)
	}
	if len(cfg.Ports) != 1 || cfg.Ports[0].HostPort != 8000 {
		t.Errorf("published ports not recorded for ps: %+v", cfg.Ports)
	}
	if cfg.Pod != "shop" || cfg.Network != "pod" || cfg.Hostname != "api" || cfg.User != "1000" || cfg.WorkDir != "/app" {
		t.Errorf("identity %+v", cfg)
	}
	if cfg.Memory != 256<<20 || cfg.CPUs != 0.5 || cfg.Restart != "on-failure" || !cfg.ReadOnly || !cfg.Init || cfg.StopSignal != "SIGINT" {
		t.Errorf("limits %+v", cfg)
	}
	wantMounts := []container.Mount{
		{Type: "volume", Source: "shop_data", Target: "/data"},
		{Type: "bind", Source: filepath.Join(s.File.Dir, "src"), Target: "/app", ReadOnly: true},
		{Type: "tmpfs", Target: "/tmp"},
	}
	if !reflect.DeepEqual(cfg.Mounts, wantMounts) {
		t.Errorf("mounts %+v", cfg.Mounts)
	}
	if !reflect.DeepEqual(cfg.ExtraHosts, []string{"api:127.0.0.1", "db:127.0.0.1"}) {
		t.Errorf("hosts %v", cfg.ExtraHosts)
	}
	if cfg.Labels[labelProject] != "shop" || cfg.Labels[labelService] != "api" || len(cfg.Labels[labelHash]) != 16 {
		t.Errorf("labels %v", cfg.Labels)
	}

	again, _ := s.config("api", s.File.Services["api"], img, "pod")
	s.File.Services["api"].Env["A"] = "changed"
	changed, _ := s.config("api", s.File.Services["api"], img, "pod")
	if again.Labels[labelHash] != cfg.Labels[labelHash] || changed.Labels[labelHash] == cfg.Labels[labelHash] {
		t.Error("config hash must be stable and change with the configuration")
	}

	db, _ := s.config("db", s.File.Services["db"], img, "host")
	if db.Pod != "" || db.Cmd[0] != "python3" || db.WorkDir != "/" {
		t.Errorf("image defaults not used: %+v", db)
	}
}

func TestPortsAndVolumes(t *testing.T) {
	s := load(t, "services:\n  a: {image: x, ports: [\"80:80\"]}\n  b: {image: y, ports: [\"81:80\", \"53:53/udp\"]}\n")
	ports, err := s.ports()
	if err != nil || len(ports) != 3 {
		t.Fatalf("ports %v %v", ports, err)
	}
	s = load(t, "services:\n  a: {image: x, ports: [\"80:80\"]}\n  b: {image: y, ports: [\"80:8080\"]}\n")
	if _, err := s.ports(); err == nil || !strings.Contains(err.Error(), "both publish") {
		t.Errorf("duplicate host port: %v", err)
	}
	s = load(t, "services:\n  a: {image: x, ports: [\"nope\"]}\n")
	if _, err := s.ports(); err == nil {
		t.Error("invalid port accepted")
	}

	if got := s.volumeSpec("/abs:/x"); got != "/abs:/x" {
		t.Errorf("absolute bind %q", got)
	}
	if got := s.volumeSpec("cache:/c"); got != s.File.Name+"_cache:/c" {
		t.Errorf("named volume %q", got)
	}
}

func TestContainersFiltersByProject(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	s := load(t, "name: p1\nservices: {web: {image: x}}\n")
	container.New("p1-web", container.Config{Labels: map[string]string{labelProject: "p1", labelService: "web"}})
	container.New("p2-web", container.Config{Labels: map[string]string{labelProject: "p2", labelService: "web"}})
	container.New("loose", container.Config{})
	got := s.Containers()
	if len(got) != 1 || got["web"].Name != "p1-web" {
		t.Errorf("containers %v", got)
	}
	if b := s.Builder(true); b.Dir != s.File.Dir || !b.NoCache || b.Tag("x") != "p1-x:latest" {
		t.Errorf("builder %+v", b)
	}
}

func TestIdentityAndAllowNet(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	s := load(t, `
name: shop
services:
  db: {image: x, container_name: pg}
  agent:
    image: x
    hostname: box
    labels: {team: a, kaiten.project: other, kaiten.config-hash: x}
    allow_net: [github.com]
`)
	img := &image.Image{ID: "sha256:abc"}
	agent, err := s.config("agent", s.File.Services["agent"], img, "pod")
	if err != nil {
		t.Fatal(err)
	}
	if agent.Hostname != "box" || agent.Labels["team"] != "a" || agent.Labels[labelProject] != "shop" || len(agent.Labels[labelHash]) != 16 {
		t.Errorf("identity %+v", agent)
	}
	if agent.Network != "none" || len(agent.Networks) != 1 || len(agent.AllowNet) != 2 {
		t.Errorf("network %+v", agent)
	}
	if got := strings.Join(agent.ExtraHosts, " "); got != "agent:10.89.0.2 db:10.89.0.3 pg:10.89.0.3" {
		t.Errorf("hosts %s", got)
	}
	if db, _ := s.config("db", s.File.Services["db"], img, "pod"); db.Network != "pasta" || len(db.AllowNet) > 0 || s.containerName("db") != "pg" || s.containerName("agent") != "shop-agent" {
		t.Errorf("db %+v", db)
	}
	if _, err := s.config("agent", s.File.Services["agent"], img, "host"); err == nil {
		t.Error("allow_net on the host network was accepted")
	}
}
