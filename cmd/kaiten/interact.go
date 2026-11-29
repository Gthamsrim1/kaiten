// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/fsutil"
	"github.com/Gthamsrim1/kaiten/internal/registry"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

func cmdExec(args []string) {
	cmd := newCommand("exec", "[OPTIONS] CONTAINER COMMAND [ARG...]")
	o := runtime.ExecOptions{}
	cmd.BoolVar(&o.Interactive, "i", false, "keep STDIN open")
	cmd.BoolVar(&o.Tty, "t", false, "allocate a pseudo-TTY")
	cmd.BoolVar(&o.Detach, "d", false, "run the command in the background")
	user := cmd.string("u,user", "", "username or UID[:GID]")
	wd := cmd.string("w,workdir", "", "working directory")
	env := cmd.list("e,env", "set environment variables")
	rest := cmd.parse(args)
	if len(rest) < 2 {
		cmd.Usage()
		os.Exit(1)
	}
	c, err := container.Find(rest[0])
	if err != nil {
		fatal(err)
	}
	o.Cmd, o.User, o.WorkDir, o.Env = rest[1:], *user, *wd, *env
	code, err := runtime.Exec(c, o)
	if err != nil {
		fatal(err)
	}
	os.Exit(code)
}

func cmdLogs(args []string) {
	cmd := newCommand("logs", "[OPTIONS] CONTAINER")
	follow := cmd.bool("f,follow", "follow log output")
	tail := cmd.string("n,tail", "all", "number of lines to show from the end")
	names := cmd.parse(args)
	if len(names) != 1 {
		cmd.Usage()
		os.Exit(1)
	}
	c, err := container.Find(names[0])
	if err != nil {
		fatal(err)
	}
	f, err := os.Open(container.Dir(c.ID, "container.log"))
	if err != nil {
		return
	}
	defer f.Close()

	if n, err := strconv.Atoi(*tail); err == nil {
		data, _ := io.ReadAll(f)
		lines := bytes.SplitAfter(data, []byte("\n"))
		if len(lines) > 0 && len(lines[len(lines)-1]) == 0 {
			lines = lines[:len(lines)-1]
		}
		os.Stdout.Write(bytes.Join(lines[max(0, len(lines)-n):], nil))
	} else {
		io.Copy(os.Stdout, f)
	}

	for *follow {
		if _, err := io.Copy(os.Stdout, f); err != nil {
			return
		}
		if !container.Alive(c.State.ShimPid, c.ID) {
			io.Copy(os.Stdout, f)
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func cmdTop(args []string) {
	eachContainerQuiet(newCommand("top", "CONTAINER").parse(args), func(c *container.Container) error {
		if c.State.Status != container.Running {
			return fmt.Errorf("container %s is not running", c.Name)
		}
		ns, err := os.Readlink(fmt.Sprintf("/proc/%d/ns/pid", c.State.Pid))
		if err != nil {
			return err
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 3, ' ', 0)
		fmt.Fprintln(w, "PID\tUID\tCMD")
		procs, _ := filepath.Glob("/proc/[0-9]*")
		for _, p := range procs {
			if other, _ := os.Readlink(p + "/ns/pid"); other != ns {
				continue
			}
			cmdline, _ := os.ReadFile(p + "/cmdline")
			st, _ := os.ReadFile(p + "/status")
			uid := ""
			for _, line := range strings.Split(string(st), "\n") {
				if v, ok := strings.CutPrefix(line, "Uid:"); ok {
					uid = strings.Fields(v)[0]
				}
			}
			fmt.Fprintf(w, "%s\t%s\t%s\n", filepath.Base(p), uid, strings.ReplaceAll(strings.TrimRight(string(cmdline), "\x00"), "\x00", " "))
		}
		return w.Flush()
	})
}

func cmdStats(args []string) {
	cmd := newCommand("stats", "[OPTIONS] [CONTAINER...]")
	noStream := cmd.bool("no-stream", "print a single sample and exit")
	names := cmd.parse(args)
	for {
		list, _ := container.List()
		before := map[string]int64{}
		for _, c := range list {
			before[c.ID] = cgroupStat(c, "cpu.stat", "usage_usec")
		}
		time.Sleep(time.Second)
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 3, ' ', 0)
		if !*noStream {
			fmt.Print("\033[H\033[2J")
		}
		fmt.Fprintln(w, "CONTAINER ID\tNAME\tCPU %\tMEM USAGE / LIMIT\tPIDS")
		for _, c := range list {
			if c.State.Status != container.Running || (len(names) > 0 && !matches(c, names)) {
				continue
			}
			cpu := float64(cgroupStat(c, "cpu.stat", "usage_usec")-before[c.ID]) / 1e4
			limit := "unlimited"
			if c.Config.Memory > 0 {
				limit = registry.HumanSize(c.Config.Memory)
			}
			fmt.Fprintf(w, "%s\t%s\t%.2f%%\t%s / %s\t%d\n", c.ShortID(), c.Name, cpu,
				registry.HumanSize(cgroupStat(c, "memory.current", "")), limit, cgroupStat(c, "pids.current", ""))
		}
		w.Flush()
		if *noStream {
			return
		}
	}
}

func matches(c *container.Container, names []string) bool {
	for _, n := range names {
		if c.Name == n || strings.HasPrefix(c.ID, n) {
			return true
		}
	}
	return false
}

func cgroupStat(c *container.Container, file, key string) int64 {
	dir, err := runtime.CgroupDir(c)
	if err != nil {
		return 0
	}
	data, _ := os.ReadFile(filepath.Join(dir, file))
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if key == "" && len(f) == 1 {
			n, _ := strconv.ParseInt(f[0], 10, 64)
			return n
		}
		if len(f) == 2 && f[0] == key {
			n, _ := strconv.ParseInt(f[1], 10, 64)
			return n
		}
	}
	return 0
}

func cmdCp(args []string) {
	paths := newCommand("cp", "CONTAINER:SRC DEST | SRC CONTAINER:DEST").parse(args)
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
		if c.State.Status != container.Running {
			fatalf("container %s is not running", c.Name)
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
	if dir == "in" {
		src, _ = filepath.Abs(src)
	} else {
		dst, _ = filepath.Abs(dst)
	}
	self, err := os.Executable()
	if err != nil {
		fatal(err)
	}
	cmd := exec.Command("nsenter", "--target", strconv.Itoa(c.State.Pid), "--user", "--preserve-credentials", "--",
		self, "__cp", strconv.Itoa(c.State.Pid), dir, src, dst)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		os.Exit(1)
	}
}

func cpMain(args []string) error {
	if len(args) != 4 {
		return fmt.Errorf("usage: __cp PID in|out SRC DST")
	}
	root := "/proc/" + args[0] + "/root"
	src, dst := args[2], args[3]
	var err error
	if args[1] == "in" {
		dst, err = fsutil.SecureJoin(root, dst)
	} else {
		src, err = fsutil.SecureJoin(root, src)
	}
	if err != nil {
		return err
	}
	if info, err := os.Stat(dst); err == nil && info.IsDir() {
		dst = filepath.Join(dst, filepath.Base(src))
	}
	return fsutil.CopyTreeAs(src, dst, 0, 0)
}
