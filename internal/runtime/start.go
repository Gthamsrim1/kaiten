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
	"strings"
	"syscall"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/network"
)

type Stdio struct {
	In, Out, Err *os.File
	Control      *os.File
}

const ControlEnv = "KAITEN_CONTROL"

func Start(c *container.Container, attach bool) (int, error) {
	if !attach {
		return StartWith(c, nil)
	}
	return StartWith(c, &Stdio{In: os.Stdin, Out: os.Stdout, Err: os.Stderr})
}

func StartWith(c *container.Container, stdio *Stdio) (int, error) {
	attach := stdio != nil
	if c.State.Status == container.Running || c.State.Status == container.Paused {
		return 0, fmt.Errorf("container %s is already running", c.Name)
	}

	KillAll(c)
	if _, err := exec.LookPath("newuidmap"); err != nil {
		fmt.Fprintln(os.Stderr, "kaiten: warning: newuidmap not found (apt install uidmap); only root is mapped, so images that chown or switch users may fail")
	}

	cmd := exec.Command("/proc/self/exe", ShimCommand, c.ID)
	cmd.SysProcAttr = &syscall.SysProcAttr{}
	if attach {
		cmd.Stdin, cmd.Stdout, cmd.Stderr = stdio.In, stdio.Out, stdio.Err
		cmd.Env = append(os.Environ(), "KAITEN_ATTACHED=1")
		if stdio.Control != nil {
			cmd.ExtraFiles = []*os.File{stdio.Control}
			cmd.Env = append(cmd.Env, ControlEnv+"=5")
		}
	} else {
		cmd.SysProcAttr.Setsid = true
	}

	var ready *os.File
	var err error
	if c.Config.PidOf != "" {
		ready, err = startWithNetworkOf(cmd, c, c.Config.PidOf)
	} else if c.Config.Pod != "" {
		if err := adoptNetworkPod(c); err != nil {
			return 0, err
		}
		if err := ensurePod(c.Config.Pod); err != nil {
			return 0, fmt.Errorf("pod %s: %w", c.Config.Pod, err)
		}
		ready, err = startInPod(cmd, c)
	} else if id, ok := strings.CutPrefix(c.Config.Network, "container:"); ok {
		ready, err = startWithNetworkOf(cmd, c, id)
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

func InNamespace(args ...string) error { return Helper(NSCommand, args...) }

func Helper(command string, args ...string) error { return HelperOut(os.Stdout, command, args...) }

func HelperOut(out *os.File, command string, args ...string) error {
	cmd := exec.Command("/proc/self/exe", append([]string{command}, args...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, out, os.Stderr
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

func ensurePod(name string) error {
	unlock, err := home.Lock("pod-" + name)
	if err != nil {
		return err
	}
	defer unlock()
	if p, err := LoadPod(name); err == nil {
		if name == network.Pod && pastaPid(name) == 0 {
			return StartPasta(p.Pid, nil, true, false, pastaPidPath(name))
		}
		return nil
	}
	if name == network.Pod {
		_, err := CreatePod(name, nil, "pasta", false)
		return err
	}
	list, _ := container.List()
	var ports []container.Port
	shared, gateway := false, false
	for _, o := range list {
		if o.Config.Pod == name && o.Config.Network == "pod" {
			shared = true
			gateway = gateway || o.Config.WantsHostGateway()
			ports = append(ports, o.Config.Ports...)
		}
	}
	net := ""
	if _, err := exec.LookPath("pasta"); err == nil && shared {
		net = "pasta"
	}
	_, err = CreatePod(name, ports, net, gateway)
	return err
}

func startWithNetworkOf(cmd *exec.Cmd, c *container.Container, id string) (*os.File, error) {
	owner, err := container.Load(id)
	if err != nil {
		return nil, fmt.Errorf("network container: %w", err)
	}
	if owner.State.Status != container.Running || owner.State.Pid <= 0 {
		return nil, fmt.Errorf("network container %s is not running", owner.Name)
	}
	if err := image.CompleteBeforeJoin(c.Config.ImageID, false); err != nil {
		return nil, err
	}
	setgroups, _ := os.ReadFile(fmt.Sprintf("/proc/%d/setgroups", owner.State.Pid))
	return startJoined(cmd, c, owner.State.Pid, string(setgroups) != "deny\n", owner.Config.Network != "host")
}
