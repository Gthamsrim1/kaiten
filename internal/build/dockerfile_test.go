// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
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

	stages, err := ParseDockerfile(p, map[string]string{"GO": "1.24"}, "@x/")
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
	if s, _ := runStep(`["sh", "-c", "true"]`); s.Run != "sh -c true" || len(s.Cache) != 0 {
		t.Errorf("plain run %+v", s)
	}
	for _, bad := range []string{"--mount=type=secret,id=x cat /run/secrets/x", "--mount=target=/x ls", "--network=none true", "--mount=type=cache ls"} {
		if _, err := runStep(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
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
