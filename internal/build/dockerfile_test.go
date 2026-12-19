// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"os"
	"path/filepath"
	"reflect"
	goruntime "runtime"
	"testing"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/platform"
	"github.com/Gthamsrim1/kaiten/internal/project"
)

const dockerfile = `# syntax=docker/dockerfile:1
ARG GO=1.23
FROM golang:${GO}-alpine AS builder
WORKDIR /src
COPY go.mod ./
RUN go mod download && \
    echo done
COPY . .
RUN ["go", "build", "-o", "/out/app"]

FROM alpine:3.20
ENV APP_ENV=prod PORT=8080
COPY --from=builder /out/app /usr/local/bin/app
EXPOSE 8080
USER 1000
CMD ["app", "--port", "8080"]
`

func TestParseDockerfile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "Dockerfile")
	os.WriteFile(p, []byte(dockerfile), 0o644)

	stages, err := ParseDockerfile(p, map[string]string{"GO": "1.24"}, "@x/", native)
	if err != nil {
		t.Fatal(err)
	}
	if len(stages) != 2 || stages[0].Name != "@x/builder" {
		t.Fatalf("stages = %+v", stages)
	}
	b := stages[0].Recipe
	if b.From != "golang:1.24-alpine" {
		t.Errorf("build arg not substituted: %s", b.From)
	}
	if b.Steps[2].Run != "go mod download &&  echo done" {
		t.Errorf("continuation: %q", b.Steps[2].Run)
	}
	final := stages[1].Recipe
	if final.Steps[1].Copy != "--from=@x/builder /out/app /usr/local/bin/app" {
		t.Errorf("--from not rewritten: %q", final.Steps[1].Copy)
	}
	if !reflect.DeepEqual(final.Steps[0].Env, map[string]string{"APP_ENV": "prod", "PORT": "8080"}) {
		t.Errorf("env = %v", final.Steps[0].Env)
	}
	if !reflect.DeepEqual([]string(final.Cmd), []string{"app", "--port", "8080"}) || final.Steps[2].User != "1000" {
		t.Errorf("cmd/user wrong: %v %+v", final.Cmd, final.Steps)
	}
}

func TestRunMountCache(t *testing.T) {
	s, err := runStep("--mount=type=cache,id=pnpm,target=/pnpm/store --mount=type=cache,dst=/app/.next/cache pnpm install")
	if err != nil || s.Run != "pnpm install" || !reflect.DeepEqual([]string(s.Cache), []string{"/pnpm/store", "/app/.next/cache"}) {
		t.Errorf("step %+v err %v", s, err)
	}
	if s, _ := runStep(`["sh", "-c", "true"]`); shellForm(s.Run) != "sh -c true" || len(s.Cache) != 0 {
		t.Errorf("plain run %+v", s)
	}
	s, err = runStep("--mount=type=secret,id=npm,required --mount=type=ssh --mount=target=/src,rw --mount=type=tmpfs,target=/t make")
	want := []project.RunMount{{Type: "secret", ID: "npm", Target: "/run/secrets/npm", Required: true},
		{Type: "ssh", ID: "default", Target: "/run/buildkit/ssh_agent.0"},
		{Type: "bind", Source: ".", Target: "/src", Writable: true}, {Type: "tmpfs", Target: "/t"}}
	if err != nil || !reflect.DeepEqual(s.Mounts, want) {
		t.Errorf("mounts %+v err %v", s.Mounts, err)
	}
	for _, bad := range []string{"--network=none true", "--mount=type=cache ls", "--mount=type=secret ls", "--mount=type=bind ls",
		"--mount=type=weird,target=/x ls", "--mount=type=bind,from=base,target=/x ls"} {
		if _, err := runStep(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestDockerfileInstructions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Dockerfile")
	os.WriteFile(path, []byte(`FROM --platform=$BUILDPLATFORM alpine AS base
SHELL ["/bin/bash", "-eu", "-c"]
RUN echo $0
RUN ["echo", "exec"]
CMD serve
VOLUME /data /cache
VOLUME ["/logs"]
HEALTHCHECK --interval=5s --retries=2 CMD curl -f http://localhost/
ADD https://example.com/a.tgz /opt/
FROM base
SHELL ["/bin/zsh", "-c"]
HEALTHCHECK NONE
ARG TARGETARCH
RUN echo $TARGETARCH
`), 0o644)
	stages, err := ParseDockerfile(path, nil, "", native)
	if err != nil {
		t.Fatal(err)
	}
	a, b := stages[0].Recipe, stages[1].Recipe
	if !reflect.DeepEqual([]string(a.Steps[0].Shell), []string{"/bin/bash", "-eu", "-c"}) || a.Steps[1].Shell != nil || a.Steps[1].Run != "echo exec" {
		t.Errorf("shell %+v", a.Steps[:2])
	}
	if !reflect.DeepEqual([]string(a.Cmd), []string{"/bin/bash", "-eu", "-c", "serve"}) || !reflect.DeepEqual(a.Volumes, []string{"/data", "/cache", "/logs"}) {
		t.Errorf("cmd %q volumes %q", a.Cmd, a.Volumes)
	}
	if h := a.Health; h == nil || h.Interval != 5*time.Second || h.Retries != 2 || !reflect.DeepEqual(h.Test, []string{"CMD-SHELL", "curl -f http://localhost/"}) {
		t.Errorf("healthcheck %+v", a.Health)
	}
	if !a.Steps[2].Add || b.Health.Test[0] != "NONE" || b.Steps[0].Shell[0] != "/bin/zsh" || b.Steps[0].Run != "echo "+goruntime.GOARCH {
		t.Errorf("second stage %+v %+v", b.Steps, a.Steps[2])
	}
}

var native = platform.Platform{Arch: goruntime.GOARCH}

func TestDockerfilePlatforms(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Dockerfile")
	os.WriteFile(path, []byte("FROM --platform=$BUILDPLATFORM golang AS build\nARG TARGETARCH\nARG TARGETVARIANT\nRUN make $TARGETARCH$TARGETVARIANT\n"+
		"FROM build AS test\nFROM --platform=linux/s390x alpine AS other\nFROM alpine\n"), 0o644)
	stages, err := ParseDockerfile(path, nil, "", platform.Platform{Arch: "arm", Variant: "v7"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range stages {
		got = append(got, s.Recipe.Platform)
	}
	if !reflect.DeepEqual(got, []string{native.String(), native.String(), "linux/s390x", ""}) || stages[0].Recipe.Steps[0].Run != "make armv7" {
		t.Errorf("platforms %q, run %q", got, stages[0].Recipe.Steps[0].Run)
	}
	os.WriteFile(path, []byte("FROM --platform=windows/amd64 x\n"), 0o644)
	if _, err := ParseDockerfile(path, nil, "", native); err == nil {
		t.Error("windows accepted")
	}
}

func TestIgnored(t *testing.T) {
	pats := []string{"node_modules", "*.log", "**/__pycache__", "build/"}
	for path, want := range map[string]bool{
		"node_modules":           true,
		"node_modules/x/y.js":    true,
		"app.log":                true,
		"src/pkg/__pycache__":    true,
		"build/out.o":            true,
		"src/main.py":            false,
		"src/node_modules_extra": false,
	} {
		if got := ignored(loadPats(pats), path); got != want {
			t.Errorf("%s: ignored = %v", path, got)
		}
	}
}

func loadPats(p []string) []string {
	dir, _ := os.MkdirTemp("", "ign")
	defer os.RemoveAll(dir)
	data := ""
	for _, s := range p {
		data += s + "\n"
	}
	os.WriteFile(filepath.Join(dir, ".dockerignore"), []byte(data), 0o644)
	return loadIgnore(dir)
}

func TestBuilderPath(t *testing.T) {
	b := &Builder{Dir: "proj"}
	for in, want := range map[string]string{
		"":                "proj",
		"Dockerfile":      "proj/Dockerfile",
		"/abs/Dockerfile": "/abs/Dockerfile",
	} {
		if got := b.path(in); got != want {
			t.Errorf("path(%q) = %q, want %q", in, got, want)
		}
	}
}
