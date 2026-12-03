// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/fsutil"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
	"github.com/Gthamsrim1/kaiten/internal/shim"
)

const (
	cpCommand        = "__cp"
	cpStoppedCommand = "__cp_stopped"
)

func cmdCp(args []string) {
	cmd := newCommand("cp", "[OPTIONS] CONTAINER:SRC DEST|- | SRC|- CONTAINER:DEST")
	archive := cmd.bool("a,archive", "keep uid and gid of the copied files")
	paths := cmd.parse(args)
	if len(paths) != 2 {
		fatalf("cp requires a source and a destination")
	}
	side := func(p string) (*container.Container, string) {
		name, path, ok := strings.Cut(p, ":")
		if !ok || strings.HasPrefix(p, "/") || strings.HasPrefix(p, ".") {
			return nil, p
		}
		c, err := container.Find(name)
		if err != nil {
			fatal(err)
		}
		return c, path
	}
	sc, src := side(paths[0])
	dc, dst := side(paths[1])
	if (sc == nil) == (dc == nil) {
		fatalf("exactly one of the paths must be CONTAINER:PATH")
	}
	c, dir := sc, "out"
	if dc != nil {
		c, dir = dc, "in"
	}
	if dir == "in" && src != "-" {
		src, _ = filepath.Abs(src)
	} else if dir == "out" && dst != "-" {
		dst, _ = filepath.Abs(dst)
	}
	copyContainer(c, dir, src, dst, strconv.FormatBool(*archive), os.Stdout)
}

func cmdExport(args []string) {
	cmd := newCommand("export", "[OPTIONS] CONTAINER")
	output := cmd.string("o,output", "", "write to a file instead of STDOUT")
	rest := cmd.parse(args)
	if len(rest) != 1 {
		fatalf("export requires exactly one container")
	}
	c, err := container.Find(rest[0])
	if err != nil {
		fatal(err)
	}
	out := os.Stdout
	if *output != "" {
		if out, err = os.Create(*output); err != nil {
			fatal(err)
		}
		defer out.Close()
	} else if isTerminal(out) {
		fatalf("refusing to write a tar archive to a terminal: use -o FILE or redirect the output")
	}
	copyContainer(c, "export", "/", "-", "true", out)
}

func copyContainer(c *container.Container, dir, src, dst, keep string, out *os.File) {
	if c.State.Status != container.Running {
		if err := runtime.HelperOut(out, cpStoppedCommand, c.ID, dir, src, dst, keep); err != nil {
			fatal(err)
		}
		return
	}
	self, err := os.Executable()
	if err != nil {
		fatal(err)
	}
	pid := strconv.Itoa(c.State.Pid)
	run := exec.Command("nsenter", "--target", pid, "--user", "--preserve-credentials", "--",
		self, cpCommand, "/proc/"+pid+"/root", dir, src, dst, keep)
	run.Stdin, run.Stdout, run.Stderr = os.Stdin, out, os.Stderr
	if err := run.Run(); err != nil {
		os.Exit(1)
	}
}

func cpMain(command string, args []string) error {
	if len(args) != 5 {
		return fmt.Errorf("usage: %s ROOT|ID in|out SRC DST ARCHIVE", command)
	}
	root, dir, src, dst := args[0], args[1], args[2], args[3]
	archive := args[4] == "true"
	if command == cpStoppedCommand {
		full, status, err := runtime.ChildReady()
		if err != nil {
			return err
		}
		defer status.Close()
		c, err := container.Load(root)
		if err == nil {
			root, err = shim.MountRootfs(c, full)
		}
		if err == nil {
			err = copyIn(root, dir, src, dst, archive)
		}
		if err != nil {
			fmt.Fprintln(status, err)
			return err
		}
		fmt.Fprintln(status, "ok")
		return nil
	}
	return copyIn(root, dir, src, dst, archive)
}

func copyIn(root, dir, src, dst string, archive bool) error {
	if dir == "export" {
		return writeTar(os.Stdout, root+"/", root+"/", mountPoints(root))
	}
	var err error
	if dir == "in" {
		dst, err = fsutil.SecureJoin(root, dst)
	} else {
		src, err = fsutil.SecureJoin(root, src)
	}
	if err != nil {
		return err
	}
	switch {
	case dst == "-":
		return writeTar(os.Stdout, src, filepath.Dir(src), nil)
	case src == "-":
		return extractTar(os.Stdin, dst, archive)
	}
	if info, err := os.Stat(dst); err == nil && info.IsDir() {
		dst = filepath.Join(dst, filepath.Base(src))
	}
	if archive {
		return fsutil.CopyTree(src, dst)
	}
	return fsutil.CopyTreeAs(src, dst, 0, 0)
}
