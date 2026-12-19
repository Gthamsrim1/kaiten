// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bufio"
	"fmt"
	"io"
	"os"

	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
)

func cmdSystem(args []string) {
	if len(args) == 0 {
		fatalf("usage: kaiten system df|prune|info|check|boot|service")
	}
	switch args[0] {
	case "df":
		systemDF(args[1:])
	case "prune":
		systemPrune(args[1:])
	case "info":
		cmdInfo(args[1:])
	case "check":
		systemCheck(args[1:])
	case "boot":
		cmdBoot(args[1:])
	case "service":
		cmdService(args[1:])
	default:
		fatalf("unknown system command %q", args[0])
	}
}

func cmdInfo(args []string) {
	newCommand("info", "").parse(args)
	_, nsErr := os.Stat("/usr/bin/newuidmap")
	yes := func(ok bool, what string) string {
		if ok {
			return good("●") + " " + what
		}
		return bad("✕") + " " + what
	}
	fmt.Println(accent(banner))
	table("  ", [][]string{
		{dimmed("version"), version},
		{dimmed("store"), home.Dir()},
		{dimmed("storage"), "chunk store (zstd) → FUSE → overlayfs"},
		{dimmed("rootless"), yes(true, "no daemon, no root")},
		{dimmed("uid range"), yes(nsErr == nil, "newuidmap for multi-user images")},
		{dimmed("network"), yes(lookPathOK("pasta"), "pasta for private networks and ports")},
	})
	fmt.Println()
}

func cmdImport(args []string) {
	cmd := newCommand("import", "DIR|TARBALL|- [REPOSITORY[:TAG]]")
	rest := cmd.parse(args)
	if len(rest) == 0 {
		cmd.Usage()
		os.Exit(1)
	}
	unlock, err := home.RLock("store")
	if err != nil {
		fatal(err)
	}
	defer unlock()
	st, err := image.Objects()
	if err != nil {
		fatal(err)
	}

	var entries []layer.Entry
	if info, err := os.Stat(rest[0]); err == nil && info.IsDir() {
		entries, err = layer.FromDir(rest[0], st)
		if err != nil {
			fatal(err)
		}
	} else {
		r, err := openTar(rest[0])
		if err != nil {
			fatal(err)
		}
		budget, err := image.NewBudget()
		if err != nil {
			fatal(err)
		}
		if entries, err = layer.FromTar(r, st, budget); err != nil {
			st.Discard()
			fatal(err)
		}
	}
	st.Sync()
	img, err := image.NewLocal(nil, [][]layer.Entry{entries}, image.Config{Cmd: []string{"/bin/sh"}})
	if err != nil {
		fatal(err)
	}
	if len(rest) > 1 {
		if err := image.Tag(rest[1], img.ID); err != nil {
			fatal(err)
		}
	}
	fmt.Println(img.ID)
}

func openTar(path string) (io.Reader, error) {
	var f io.Reader = os.Stdin
	if path != "-" {
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		f = file
	}
	return layer.Decompress(bufio.NewReader(f))
}
