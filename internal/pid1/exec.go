// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pid1

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	goruntime "runtime"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/passwd"
	"golang.org/x/sys/unix"
)

const ExecCommand = "__exec"

type ExecSpec struct {
	Pid     int
	JoinNet bool
	Config  container.Config
	User    passwd.User
	WorkDir string
	Cmd     []string
	Env     []string
	Cgroup  string
}

func ExecMain() error {
	goruntime.GOMAXPROCS(1)
	goruntime.LockOSThread()
	hideExe()
	var s ExecSpec
	f := os.NewFile(3, "spec")
	if err := json.NewDecoder(f).Decode(&s); err != nil {
		return fmt.Errorf("exec spec: %w", err)
	}
	f.Close()

	procs := -1
	if s.Cgroup != "" {
		fd, err := unix.Open(s.Cgroup+"/cgroup.procs", unix.O_WRONLY|unix.O_CLOEXEC, 0)
		if err != nil {
			return fmt.Errorf("join cgroup: %w", err)
		}
		procs = fd
	}
	kinds := []string{"ipc", "uts", "mnt"}
	if s.JoinNet {
		kinds = append(kinds, "net")
	}
	fds := map[string]int{}
	for _, k := range append(kinds, "cgroup", "root") {
		p := fmt.Sprintf("/proc/%d/ns/%s", s.Pid, k)
		if k == "root" {
			p = fmt.Sprintf("/proc/%d/root", s.Pid)
		}
		fd, err := unix.Open(p, unix.O_RDONLY|unix.O_CLOEXEC, 0)
		if err != nil {
			return err
		}
		fds[k] = fd
	}
	if err := unix.Unshare(unix.CLONE_FS); err != nil {
		return fmt.Errorf("unshare fs: %w", err)
	}
	for _, k := range kinds {
		if err := unix.Setns(fds[k], 0); err != nil {
			return fmt.Errorf("enter %s namespace: %w", k, err)
		}
	}
	if err := unix.Fchdir(fds["root"]); err != nil {
		return err
	}
	if err := unix.Chroot("."); err != nil {
		return err
	}
	if err := os.Chdir(s.WorkDir); err != nil {
		return fmt.Errorf("working directory %s: %w", s.WorkDir, err)
	}
	if procs >= 0 {
		if _, err := unix.Write(procs, []byte("0")); err != nil {
			return fmt.Errorf("join cgroup: %w", err)
		}
	}
	if err := unix.Setns(fds["cgroup"], 0); err != nil {
		return fmt.Errorf("enter cgroup namespace: %w", err)
	}

	if err := confine(s.Config); err != nil {
		return err
	}
	search := lookupEnv(s.Env, "PATH")
	if search == "" {
		search = defaultPath
	}
	os.Setenv("PATH", search)
	path, err := exec.LookPath(s.Cmd[0])
	if err != nil {
		return fmt.Errorf("exec: %q: %w", s.Cmd[0], exec.ErrNotFound)
	}
	if err := become(s.User); err != nil {
		return err
	}
	return unix.Exec(path, s.Cmd, s.Env)
}
