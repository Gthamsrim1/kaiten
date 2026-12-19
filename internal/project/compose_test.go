// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package project

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const composeSample = `
services:
  db:
    image: postgres:16-alpine
    environment:
      POSTGRES_PASSWORD: ${DB_PASS:-secret}
      POSTGRES_PORT: 5432
    volumes:
      - pgdata:/var/lib/postgresql/data
      - /var/run/extra
    healthcheck:
      test: ["CMD", "pg_isready", "-U", "postgres"]
      interval: 2s
      timeout: 5s
      retries: 4
      start_period: 1m30s
      start_interval: 500ms
    deploy:
      resources:
        limits: {cpus: "0.5", memory: 256M}
  api:
    build:
      context: ./api
      args: [VERSION=1]
    image: shop/api:dev
    command: python app.py --port 8000
    environment: [MODE=dev, "GREETING=$${HOME} stays literal"]
    env_file: [.env.api]
    ports:
      - "${API_PORT}:8000"
      - 9000
      - target: 53
        published: 5353
        protocol: udp
    volumes:
      - ./src:/app/src:ro
      - type: tmpfs
        target: /cache
    depends_on:
      db: {condition: service_healthy}
    restart: unless-stopped
    cpus: 1.5
    isolation: default
    networks: [back]
  debug:
    image: busybox
    profiles: [debug]
networks:
  back: {}
volumes:
  pgdata: {}
secrets:
  token: {file: ./token}
`

func TestLoadCompose(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "compose.yaml")
	os.WriteFile(path, []byte(composeSample), 0o644)
	os.WriteFile(filepath.Join(dir, ".env"), []byte("API_PORT=8080\n"), 0o644)
	t.Setenv("COMPOSE_PROFILES", "")
	t.Setenv("COMPOSE_PROJECT_NAME", "")

	f, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != sanitize(filepath.Base(dir)) {
		t.Errorf("name %q", f.Name)
	}
	if f.Services["debug"] != nil {
		t.Error("a service with an inactive profile was loaded")
	}

	db := f.Services["db"]
	if db.Env["POSTGRES_PASSWORD"] != "secret" || db.Env["POSTGRES_PORT"] != "5432" {
		t.Errorf("db env %v", db.Env)
	}
	if !reflect.DeepEqual(db.Volumes, []string{"pgdata:/var/lib/postgresql/data", "db-var-run-extra:/var/run/extra"}) {
		t.Errorf("db volumes %v", db.Volumes)
	}
	want := Check{Cmd: "'pg_isready' '-U' 'postgres'", Interval: 2 * time.Second, Timeout: 5 * time.Second, Retries: 4,
		StartPeriod: 90 * time.Second, StartInterval: 500 * time.Millisecond}
	if db.Ready != want {
		t.Errorf("db ready %+v", db.Ready)
	}
	if db.CPUs != 0.5 || db.Memory != "256M" {
		t.Errorf("db limits %v %q", db.CPUs, db.Memory)
	}

	api := f.Services["api"]
	if api.Image != "api" || f.Images["api"] == nil {
		t.Fatalf("api image %q recipes %v", api.Image, f.Images)
	}
	r := f.Images["api"]
	if r.Dockerfile != "api/Dockerfile" || r.Context != "./api" || r.Tag != "shop/api:dev" || r.Args["VERSION"] != "1" {
		t.Errorf("api recipe %+v", r)
	}
	if f.ImageTag("api") != "shop/api:dev" {
		t.Errorf("api tag %q", f.ImageTag("api"))
	}
	if !reflect.DeepEqual([]string(api.Command), []string{"python", "app.py", "--port", "8000"}) {
		t.Errorf("api command %q", api.Command)
	}
	if api.Env["GREETING"] != "${HOME} stays literal" || api.Env["MODE"] != "dev" {
		t.Errorf("api env %v", api.Env)
	}
	if !reflect.DeepEqual(api.Ports, []string{"8080:8000", "9000", "5353:53/udp"}) {
		t.Errorf("api ports %v", api.Ports)
	}
	if !reflect.DeepEqual(api.Volumes, []string{"./src:/app/src:ro"}) || !reflect.DeepEqual([]string(api.Tmpfs), []string{"/cache"}) {
		t.Errorf("api volumes %v tmpfs %v", api.Volumes, api.Tmpfs)
	}
	if !reflect.DeepEqual(api.After, []string{"db"}) || api.Restart != "unless-stopped" || api.CPUs != 1.5 {
		t.Errorf("api after %v restart %q cpus %v", api.After, api.Restart, api.CPUs)
	}
	if order, _ := f.Order(); !reflect.DeepEqual(order, []string{"db", "api"}) {
		t.Errorf("order %v", order)
	}

	warnings := []string{"service api: isolation is not supported and is ignored"}
	if !reflect.DeepEqual(f.Warnings, warnings) {
		t.Errorf("warnings %q", f.Warnings)
	}
}

func TestLoadComposeProfilesAndErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "docker-compose.yml")
	os.WriteFile(path, []byte(composeSample), 0o644)
	t.Setenv("COMPOSE_PROFILES", "debug")
	t.Setenv("API_PORT", "7000")
	t.Setenv("COMPOSE_PROJECT_NAME", "named")
	f, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if f.Services["debug"] == nil || f.Name != "named" || f.Services["api"].Ports[0] != "7000:8000" {
		t.Errorf("profiles, project name or shell env not applied: %v %q %v", f.Services["debug"], f.Name, f.Services["api"].Ports)
	}

	for doc, msg := range map[string]string{
		"services:\n  a:\n    command: x\n":                    "image or build is required",
		"services:\n  a:\n    image: x\n    depends_on: [b]\n": `unknown service "b"`,
		"services:\n  a:\n    image: ${NEEDED:?set NEEDED}\n":  "variable NEEDED is required",
		"services:\n  a:\n    image: x\n    healthcheck: {test: [BAD]}\n  b:\n    image: y\n    depends_on: {a: {condition: service_healthy}}\n": `"BAD" is not supported`,
	} {
		os.WriteFile(path, []byte(doc), 0o644)
		if _, err := Load(path); err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("%q: got %v, want %q", doc, err, msg)
		}
	}
}

func TestComposeInterpolate(t *testing.T) {
	t.Setenv("SET", "v")
	t.Setenv("EMPTY", "")
	vars := map[string]string{"FILE": "f"}
	for in, want := range map[string]string{
		"$SET ${SET} $$SET":                "v v $SET",
		"${EMPTY:-d} ${EMPTY-d} ${NOPE-d}": "d  d",
		"${SET:+alt} ${EMPTY:+alt}x":       "alt x",
		"${FILE} $NOPE.":                   "f .",
	} {
		if got, err := composeInterpolate(in, vars); err != nil || got != want {
			t.Errorf("%q: got %q %v, want %q", in, got, err, want)
		}
	}
}

func TestReadyCheckForms(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "kaiten.yml")
	os.WriteFile(path, []byte(`
services:
  short:
    image: x
    ready: test -f /ready
  long:
    image: x
    ready:
      cmd: pg_isready
      interval: 1s
      timeout: 3s
      retries: 5
      start_period: 10s
`), 0o644)
	f, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if f.Services["short"].Ready != (Check{Cmd: "test -f /ready"}) {
		t.Errorf("short %+v", f.Services["short"].Ready)
	}
	want := Check{Cmd: "pg_isready", Interval: time.Second, Timeout: 3 * time.Second, Retries: 5, StartPeriod: 10 * time.Second}
	if f.Services["long"].Ready != want {
		t.Errorf("long %+v", f.Services["long"].Ready)
	}

	for doc, msg := range map[string]string{
		"services:\n  a:\n    image: x\n    ready: {interval: 1s}\n":           "ready: cmd is required",
		"services:\n  a:\n    image: x\n    ready: {cmd: x, every: 1s}\n":      `unknown field "every"`,
		"services:\n  a:\n    image: x\n    ready: {cmd: x, interval: soon}\n": "soon",
		"services:\n  a:\n    image: x\n    ready: {cmd: x, retries: -1}\n":    "cannot be negative",
	} {
		os.WriteFile(path, []byte(doc), 0o644)
		if _, err := Load(path); err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("%q: got %v, want %q", doc, err, msg)
		}
	}
}

func TestComposeNetworks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compose.yaml")
	os.WriteFile(path, []byte("services:\n  web:\n    image: x\n    networks: [front]\n"+
		"  api:\n    image: x\n    networks:\n      back:\n      front: {aliases: [svc]}\n  worker:\n    image: x\n"+
		"networks:\n  front: {}\n  back: {}\n"), 0o644)
	f, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Networks(); strings.Join(got, ",") != "back,default,front" {
		t.Errorf("networks = %v", got)
	}
	if got := f.NetworksOf("api"); strings.Join(got, ",") != "back,front" {
		t.Errorf("api networks = %v", got)
	}
	if got := f.NetworksOf("worker"); strings.Join(got, ",") != "default" {
		t.Errorf("worker networks = %v", got)
	}
	os.WriteFile(path, []byte("services:\n  web:\n    image: x\n    networks: [\"bad name\"]\n"), 0o644)
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "invalid name") {
		t.Errorf("bad network name: %v", err)
	}
}

func TestComposeIdentityTargetAndAllowNet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compose.yaml")
	write := func(svc string) (*File, error) {
		os.WriteFile(path, []byte("services:\n  web:\n    build: {context: ., target: dev}\n"+svc), 0o644)
		return Load(path)
	}
	f, err := write("    container_name: my-web\n    hostname: box\n    labels: [a=1, b]\n    x-allow-net: [GitHub.com, \"db.example.com:5432\"]\n  db: {image: x, labels: {n: 5}}\n")
	if err != nil {
		t.Fatal(err)
	}
	web := f.Services["web"]
	if len(f.Warnings) > 0 || f.Images["web"].Target != "dev" || web.ContainerName != "my-web" || web.Hostname != "box" {
		t.Errorf("%v %+v %+v", f.Warnings, f.Images["web"], web)
	}
	if b, ok := web.Labels["b"]; web.Labels["a"] != "1" || !ok || b != "" || f.Services["db"].Labels["n"] != "5" {
		t.Errorf("labels %v %v", web.Labels, f.Services["db"].Labels)
	}
	if strings.Join(web.AllowNet, " ") != "github.com:80 github.com:443 db.example.com:5432" || strings.Join(f.Networks(), " ") != "default" {
		t.Errorf("allow-net %v, networks %v", web.AllowNet, f.Networks())
	}
	for svc, want := range map[string]string{
		"    x-allow-net: []\n":                               "empty",
		"    x-allow-net:\n":                                  "empty",
		"    x-allow-net: [\"*.example.com\"]\n":              "exact name",
		"    allow_net: [github.com]\n":                       "x-allow-net",
		"    x-allow_net: [github.com]\n":                     "x-allow-net",
		"    x-allow-net: [github.com]\n    ports: [80:80]\n": "cannot be combined",
		"    container_name: a/b\n":                           "container_name",
	} {
		if _, err := write(svc); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", svc, err)
		}
	}
}
