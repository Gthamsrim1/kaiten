// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/passwd"
	"github.com/Gthamsrim1/kaiten/internal/pty"
)

type ExecOptions struct {
	Cmd         []string
	Env         []string
	User        string
	WorkDir     string
	Tty         bool
	Interactive bool
	Detach      bool
}

func Exec(c *container.Container, o ExecOptions) (int, error) {
	if c.State.Status != container.Running {
		return 0, fmt.Errorf("container %s is not running", c.Name)
	}
	root := fmt.Sprintf("/proc/%d/root", c.State.Pid)

	spec := o.User
	if spec == "" {
		spec = c.Config.User
	}
	u, err := passwd.Lookup(root, spec)
	if err != nil {
		return 126, err
	}
	wd := o.WorkDir
	if wd == "" {
		wd = c.Config.WorkDir
	}
	if wd == "" {
		wd = "/"
	}

	args := []string{"--target", strconv.Itoa(c.State.Pid), "--user", "--mount", "--pid", "--uts",
		"--ipc", "--cgroup", "--root", "--wdns=" + wd}
	if sg, _ := os.ReadFile(fmt.Sprintf("/proc/%d/setgroups", c.State.Pid)); strings.TrimSpace(string(sg)) == "deny" {
		if u.UID != 0 {
			return 126, fmt.Errorf("user %s needs multiple uids mapped: install uidmap", spec)
		}
		args = append(args, "--preserve-credentials")
	} else {
		args = append(args, "--setuid", strconv.Itoa(int(u.UID)), "--setgid", strconv.Itoa(int(u.GID)))
	}
	if c.Config.Network != "host" {
		args = append(args, "--net")
	}
	cmd := exec.Command("nsenter", append(append(args, "--"), o.Cmd...)...)

	env := append(append([]string(nil), c.Config.Env...), o.Env...)
	env = append(env, "HOME="+u.Home, "HOSTNAME="+c.Config.Hostname)
	if o.Tty {
		env = append(env, "TERM=xterm")
	}
	cmd.Env = env

	var master *os.File
	switch {
	case o.Tty:
		m, slave, err := pty.Open(filepath.Join(root, "dev", "pts"))
		if err != nil {
			return 126, fmt.Errorf("allocate tty: %w", err)
		}
		defer m.Close()
		master = m
		cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
		defer slave.Close()
	case o.Detach:
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	default:
		if o.Interactive {
			cmd.Stdin = os.Stdin
		}
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	}

	if dir, err := CgroupDir(c); err == nil {
		if f, err := os.Open(dir); err == nil {
			defer f.Close()
			if cmd.SysProcAttr == nil {
				cmd.SysProcAttr = &syscall.SysProcAttr{}
			}
			cmd.SysProcAttr.UseCgroupFD, cmd.SysProcAttr.CgroupFD = true, int(f.Fd())
		}
	}
	if err := cmd.Start(); err != nil {
		return 126, err
	}
	if o.Detach {
		return 0, cmd.Process.Release()
	}
	attached := make(chan struct{})
	if master != nil {
		cmd.Stdin.(*os.File).Close()
		var in io.Reader
		if o.Interactive {
			in = os.Stdin
		}
		go func() { pty.Attach(master, in, os.Stdout); close(attached) }()
	} else {
		close(attached)
	}

	err = cmd.Wait()
	<-attached
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	return 0, err
}
