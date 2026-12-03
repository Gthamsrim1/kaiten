// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/dockerapi"
	"github.com/Gthamsrim1/kaiten/internal/image"
)

func defaultSocket() string {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "kaiten-"+strconv.Itoa(os.Getuid()))
	}
	return filepath.Join(dir, "kaiten", "docker.sock")
}

func cmdService(args []string) {
	cmd := newCommand("system service", "[--socket PATH]")
	socket := cmd.string("socket", defaultSocket(), "unix socket to serve the Docker Engine API on")
	cmd.parse(args)
	s := &dockerapi.Server{Version: version, Create: apiCreate}
	l, err := s.Listen(*socket)
	if err != nil {
		fatal(err)
	}
	fmt.Fprintf(os.Stderr, "kaiten: serving the Docker API on %s\n  export DOCKER_HOST=unix://%s\n", *socket, *socket)
	fatal(s.Serve(l))
}

func apiCreate(name string, args []string) (*container.Container, error) {
	f := newRunFlags("create")
	f.Init("create", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	rest := f.parse(args)
	if len(rest) == 0 {
		return nil, fmt.Errorf("no image given")
	}
	img, err := image.Get(rest[0])
	if err != nil {
		return nil, err
	}
	cfg, err := f.config(img, rest[0], rest[1:])
	if err != nil {
		return nil, err
	}
	return container.New(name, cfg)
}
