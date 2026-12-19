// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pid1

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	goruntime "runtime"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/passwd"
	"golang.org/x/sys/unix"
)

const defaultPath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

const ExecFD = 4

func Main(id string) error {
	goruntime.LockOSThread()
	hideExe()
	unix.CloseOnExec(ExecFD)

	start := os.NewFile(3, "go")
	if _, err := io.ReadFull(start, make([]byte, 1)); err != nil {
		return fmt.Errorf("aborted before start")
	}
	start.Close()

	c, err := container.Load(id)
	if err != nil {
		return err
	}
	cfg := c.Config
	rootfs := container.Dir(id, "rootfs")

	if cfg.Pod != "" && cfg.OwnNetwork() {
		for _, f := range []string{"/proc/sys/net/ipv4/ip_forward", "/proc/sys/net/ipv6/conf/all/forwarding"} {
			if err := os.WriteFile(f, []byte("0"), 0); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("turn off forwarding: %w", err)
			}
		}
	}
	if err := mountKernelFS(rootfs, cfg.Network != "host", cfg.Privileged, cfg.Sysctls); err != nil {
		return err
	}
	if err := pivot(rootfs, cfg.ReadOnly); err != nil {
		return err
	}
	if err := unix.Sethostname([]byte(cfg.Hostname)); err != nil {
		return err
	}

	if _, err := unix.Setsid(); err != nil {
		return err
	}
	if n := os.Getenv("KAITEN_PTY"); n != "" {
		os.Unsetenv("KAITEN_PTY")
		if err := reopenTTY("/dev/pts/" + n); err != nil {
			return err
		}
	}
	if cfg.OwnNetwork() {
		LoopbackUp()
	}

	u, err := passwd.Lookup("/", cfg.User)
	if err != nil {
		return err
	}
	if err := u.AddGroups("/", cfg.GroupAdd); err != nil {
		return err
	}
	if denied, _ := os.ReadFile("/proc/self/setgroups"); len(cfg.GroupAdd) > 0 && string(denied) == "deny\n" {
		return fmt.Errorf("--group-add needs multiple uids mapped: install uidmap")
	}
	env := environ(cfg, u)

	if err := confine(cfg); err != nil {
		return err
	}

	if cfg.WorkDir != "" {
		os.MkdirAll(cfg.WorkDir, 0o755)
		if err := os.Chdir(cfg.WorkDir); err != nil {
			return fmt.Errorf("working directory %s: %w", cfg.WorkDir, err)
		}
	}

	if len(cfg.Cmd) == 0 {
		return fmt.Errorf("no command specified")
	}
	os.Setenv("PATH", lookupEnv(env, "PATH"))
	path, err := exec.LookPath(cfg.Cmd[0])
	if err != nil {
		return fmt.Errorf("exec: %q: executable file not found in $PATH", cfg.Cmd[0])
	}

	if cfg.Init {
		return supervise(path, cfg.Cmd, env, u)
	}
	if err := become(u); err != nil {
		return err
	}
	return unix.Exec(path, cfg.Cmd, env)
}

func reopenTTY(path string) error {
	fd, err := unix.Open(path, unix.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	for i := 0; i < 3; i++ {
		if err := unix.Dup3(fd, i, 0); err != nil {
			return err
		}
	}
	unix.Close(fd)
	return unix.IoctlSetInt(0, unix.TIOCSCTTY, 0)
}

func LoopbackUp() error {
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	ifr, err := unix.NewIfreq("lo")
	if err != nil {
		return err
	}
	if err := unix.IoctlIfreq(fd, unix.SIOCGIFFLAGS, ifr); err != nil {
		return err
	}
	ifr.SetUint16(ifr.Uint16() | unix.IFF_UP)
	return unix.IoctlIfreq(fd, unix.SIOCSIFFLAGS, ifr)
}

func become(u passwd.User) error {
	groups := make([]int, len(u.Groups))
	for i, g := range u.Groups {
		groups[i] = int(g)
	}
	if err := unix.Setgroups(groups); err != nil && err != unix.EPERM {
		return fmt.Errorf("setgroups: %w", err)
	}
	if err := unix.Setresgid(int(u.GID), int(u.GID), int(u.GID)); err != nil {
		return fmt.Errorf("setgid %d: %w (is uidmap installed?)", u.GID, err)
	}
	if err := unix.Setresuid(int(u.UID), int(u.UID), int(u.UID)); err != nil {
		return fmt.Errorf("setuid %d: %w (is uidmap installed?)", u.UID, err)
	}
	return nil
}

func environ(cfg container.Config, u passwd.User) []string {
	env := append([]string(nil), cfg.Env...)
	defaults := map[string]string{"PATH": defaultPath, "HOSTNAME": cfg.Hostname, "HOME": u.Home}
	if cfg.Tty {
		defaults["TERM"] = "xterm"
	}
	for k, v := range defaults {
		if lookupEnv(env, k) == "" {
			env = append(env, k+"="+v)
		}
	}
	return env
}

func lookupEnv(env []string, key string) string {
	for i := len(env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(env[i], key+"="); ok {
			return v
		}
	}
	return ""
}
