// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/progress"
)

func cmdSystem(args []string) {
	if len(args) == 0 {
		fatalf("usage: kaiten system df|prune|info|check|boot|service")
	}
	switch args[0] {
	case "df":
		systemDF()
	case "prune":
		list, _ := container.List()
		for _, c := range list {
			if c.State.Status == container.Exited || c.State.Status == container.Created {
				if err := removeContainer(c, false); err == nil {
					fmt.Println(dimmed("○"), "removed container", c.Name)
				}
			}
		}
		pruneBuildCache(0, false)
		cmdImagePrune(args[1:])
	case "info":
		cmdInfo()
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

func systemDF() {
	logical, onDisk, err := image.Usage()
	if err != nil {
		fatal(err)
	}
	imgs, _ := image.List()
	list, _ := container.List()
	fmt.Println()
	table("  ", [][]string{
		{accent("images"), fmt.Sprint(len(imgs)), progress.Human(onDisk) + dimmed(" on disk"), dimmed(progress.Human(logical) + " unpacked")},
		{accent("containers"), fmt.Sprint(len(list)), progress.Human(dirSize(home.Path("containers"))) + dimmed(" on disk"), ""},
		{accent("volumes"), fmt.Sprint(len(volumes())), progress.Human(dirSize(home.Path("volumes"))) + dimmed(" on disk"), ""},
	})
	if logical > 0 && onDisk < logical {
		fmt.Println()
		fmt.Println(dimmed(fmt.Sprintf("  shared chunks and zstd keep images at %.0f%% of their unpacked size", 100*float64(onDisk)/float64(logical))))
	}
}

func dirSize(dir string) int64 {
	var n int64
	filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info.Mode().IsRegular() {
			n += info.Size()
		}
		return nil
	})
	return n
}

func cmdInfo() {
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
		if entries, err = layer.FromTar(r, st); err != nil {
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
