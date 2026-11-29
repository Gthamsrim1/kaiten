// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pid1

import (
	"os"
	"os/signal"
	"strings"
	"syscall"
	"unsafe"

	"github.com/Gthamsrim1/kaiten/internal/passwd"
	"golang.org/x/sys/unix"
)

func supervise(path string, argv, env []string, u passwd.User) error {
	groups := make([]uint32, len(u.Groups))
	copy(groups, u.Groups)
	setgroups, _ := os.ReadFile("/proc/self/setgroups")
	noSetGroups := strings.TrimSpace(string(setgroups)) == "deny"

	unix.Prctl(unix.PR_SET_NAME, uintptr(unsafe.Pointer(&[]byte("kaiten-init\x00")[0])), 0, 0, 0)

	sigs := make(chan os.Signal, 16)
	signal.Notify(sigs)

	pid, err := syscall.ForkExec(path, argv, &syscall.ProcAttr{
		Env:   env,
		Files: []uintptr{0, 1, 2},
		Sys: &syscall.SysProcAttr{
			Credential: &syscall.Credential{Uid: u.UID, Gid: u.GID, Groups: groups, NoSetGroups: noSetGroups},
		},
	})
	if err != nil {
		return err
	}
	unix.Close(ExecFD)

	go func() {
		for s := range sigs {
			if s != syscall.SIGCHLD && s != syscall.SIGURG {
				syscall.Kill(pid, s.(syscall.Signal))
			}
		}
	}()

	for {
		var ws syscall.WaitStatus
		reaped, err := syscall.Wait4(-1, &ws, 0, nil)
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return err
		}
		if reaped == pid {
			if ws.Signaled() {
				os.Exit(128 + int(ws.Signal()))
			}
			os.Exit(ws.ExitStatus())
		}
	}
}
