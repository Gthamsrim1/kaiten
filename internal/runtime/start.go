// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/Gthamsrim1/kaiten/internal/container"
)

func Start(c *container.Container, attach bool) (int, error) {
	if c.State.Status == container.Running || c.State.Status == container.Paused {
		return 0, fmt.Errorf("container %s is already running", c.Name)
	}

	if _, err := exec.LookPath("newuidmap"); err != nil {
		fmt.Fprintln(os.Stderr, "kaiten: warning: newuidmap not found (apt install uidmap); only root is mapped, so images that chown or switch users may fail")
	}

	cmd := exec.Command("/proc/self/exe", ShimCommand, c.ID)
	cmd.SysProcAttr = &syscall.SysProcAttr{}
	if attach {
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		cmd.Env = append(os.Environ(), "KAITEN_ATTACHED=1")
	} else {
		cmd.SysProcAttr.Setsid = true
	}

	var ready *os.File
	var err error
	if c.Config.Pod != "" {
		ready, err = startInPod(cmd, c)
	} else {
		ready, err = spawn(cmd, func(pid int) error { return joinScope(c, pid) })
	}
	if err != nil {
		return 0, err
	}

	if !attach {
		err := awaitReady(ready)
		cmd.Process.Release()
		return 0, err
	}

	signal.Ignore(syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTSTP, syscall.SIGTTIN, syscall.SIGTTOU)
	relay := make(chan os.Signal, 4)
	signal.Notify(relay, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		for s := range relay {
			cmd.Process.Signal(s)
		}
	}()

	setupErr := make(chan error, 1)
	go func() { setupErr <- awaitReady(ready) }()

	werr := cmd.Wait()
	if err := <-setupErr; err != nil {
		return 125, err
	}
	var exit *exec.ExitError
	if errors.As(werr, &exit) {
		return exit.ExitCode(), nil
	}
	return 0, werr
}

func InNamespace(args ...string) error {
	cmd := exec.Command("/proc/self/exe", append([]string{NSCommand}, args...)...)
	cmd.Stderr = os.Stderr
	ready, err := spawn(cmd, nil)
	if err != nil {
		return err
	}
	rerr := awaitReady(ready)
	if err := cmd.Wait(); err != nil {
		return err
	}
	return rerr
}
