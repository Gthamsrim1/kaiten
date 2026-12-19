// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/passwd"
	"github.com/Gthamsrim1/kaiten/internal/pid1"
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
	Privileged  bool
	Timeout     time.Duration
	Output      io.Writer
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
	if err := u.AddGroups(root, c.Config.GroupAdd); err != nil {
		return 126, err
	}
	wd := o.WorkDir
	if wd == "" {
		wd = c.Config.WorkDir
	}
	if wd == "" {
		wd = "/"
	}

	args := []string{"--target", strconv.Itoa(c.State.Pid), "--pid"}
	ownNS, _ := os.Readlink("/proc/self/ns/user")
	if target, _ := os.Readlink(fmt.Sprintf("/proc/%d/ns/user", c.State.Pid)); target != ownNS {
		args = append(args, "--user")
	}
	if sg, _ := os.ReadFile(fmt.Sprintf("/proc/%d/setgroups", c.State.Pid)); strings.TrimSpace(string(sg)) == "deny" {
		if u.UID != 0 {
			return 126, fmt.Errorf("user %s needs multiple uids mapped: install uidmap", spec)
		}
		args = append(args, "--preserve-credentials")
	}
	self, err := os.Executable()
	if err != nil {
		return 126, err
	}
	cmd := exec.Command("nsenter", append(args, "--", self, pid1.ExecCommand)...)

	env := append(append([]string(nil), c.Config.Env...), o.Env...)
	if !slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "HOME=") }) {
		env = append(env, "HOME="+u.Home)
	}
	env = append(env, "HOSTNAME="+c.Config.Hostname)
	if o.Tty {
		env = append(env, "TERM=xterm")
	}
	specR, specW, err := os.Pipe()
	if err != nil {
		return 126, err
	}
	defer specR.Close()
	defer specW.Close()
	cmd.ExtraFiles = []*os.File{specR}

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
		if o.Output != nil {
			cmd.Stdout, cmd.Stderr = o.Output, o.Output
		}
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	}

	cgroup, _ := CgroupDir(c)
	if err := enterUserTree(cgroup); err != nil {
		return 126, fmt.Errorf("exec: outside your systemd user session and could not move into it: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return 126, err
	}
	specR.Close()
	if cmd.Stdout == os.Stdout && !o.Tty {
		sigs := make(chan os.Signal, 4)
		signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
		defer signal.Stop(sigs)
		go func() {
			for s := range sigs {
				syscall.Kill(-cmd.Process.Pid, s.(syscall.Signal))
			}
		}()
	}
	var timedOut atomic.Bool
	if o.Timeout > 0 && !o.Detach {
		timer := time.AfterFunc(o.Timeout, func() {
			timedOut.Store(true)
			syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			cmd.Process.Kill()
		})
		defer timer.Stop()
	}
	es := pid1.ExecSpec{Pid: c.State.Pid, JoinNet: c.Config.Network != "host", Config: c.Config,
		User: u, WorkDir: wd, Cmd: o.Cmd, Env: env, Cgroup: cgroup}
	es.Config.Privileged = es.Config.Privileged || o.Privileged

	if err := json.NewEncoder(specW).Encode(es); err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		return 126, fmt.Errorf("exec: send spec: %w", err)
	}
	specW.Close()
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
	if timedOut.Load() {
		return 124, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return 128 + int(ws.Signal()), nil
		}
		return exit.ExitCode(), nil
	}
	return 0, err
}
