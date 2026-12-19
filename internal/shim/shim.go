// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package shim

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"os/signal"
	goruntime "runtime"
	"runtime/debug"
	"runtime/pprof"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/allownet"
	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
	"golang.org/x/sys/unix"
)

func Main(id string) int {
	unix.Prctl(unix.PR_SET_THP_DISABLE, 1, 0, 0, 0)
	debug.SetMemoryLimit(shimHeadroom)
	debug.SetGCPercent(-1)
	if p := os.Getenv("KAITEN_SHIM_PROFILE"); p != "" {
		if f, err := os.Create(p); err == nil {
			pprof.StartCPUProfile(f)
			defer pprof.StopCPUProfile()
		}
		go func() {
			time.Sleep(15 * time.Second)
			if f, err := os.Create(p + ".heap"); err == nil {
				goruntime.GC()
				pprof.WriteHeapProfile(f)
				f.Close()
			}
		}()
	}

	full, status, err := runtime.ChildReady()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 125
	}
	var once sync.Once
	notify := func(err error) {
		once.Do(func() {
			if err != nil {
				fmt.Fprintf(status, "%v\n", err)
			} else {
				fmt.Fprintln(status, "ok")
			}
			status.Close()
		})
	}

	c, err := container.Load(id)
	if err == nil {
		var code int
		if code, err = run(c, full, notify); err == nil {
			return code
		}
		c.State = container.State{Status: container.Exited, ExitCode: 125, Error: err.Error(), FinishedAt: time.Now()}
		container.SaveState(c.ID, c.State)
		if c.Config.AutoRemove {
			defer removeSelf(c)
		}
	}
	notify(err)
	return 125
}

func fitMemoryLimit() {
	goruntime.GC()
	var m goruntime.MemStats
	goruntime.ReadMemStats(&m)
	debug.SetMemoryLimit(shimHeadroom + int64(m.HeapAlloc))
}

const shimHeadroom = 96 << 20

func run(c *container.Container, full bool, notify func(error)) (int, error) {
	attached := os.Getenv("KAITEN_ATTACHED") == "1"
	rootfs, err := mountRootfs(c, full)
	if err == nil {
		err = mountDev(rootfs, full, c.Config.ShmSize)
	}
	if err == nil {
		err = mountDevices(rootfs, c.Config.Devices)
	}
	if err == nil {
		err = writeEtcFiles(c, rootfs)
	}
	if err == nil {
		err = mountVolumes(rootfs, c.Config.Mounts)
	}
	if err != nil {
		return 0, err
	}
	fitMemoryLimit()
	os.Remove(container.Dir(c.ID, "stopped"))
	term := make(chan os.Signal, 1)
	signal.Notify(term, syscall.SIGTERM)

	for {
		code, err := runOnce(c, rootfs, attached, notify)
		if err != nil {
			return 0, err
		}
		restart := shouldRestart(c, code)
		c.State.Status, c.State.ExitCode, c.State.FinishedAt = container.Exited, code, time.Now()
		if restart {
			c.State.Status = container.Restarting
		}
		c.State.Pid = 0
		container.SaveState(c.ID, c.State)

		if !restart {
			closeRemote()
			if c.Config.AutoRemove {
				removeSelf(c)
			}
			return code, nil
		}
		c.State.Restarts++
		terminated := false
		select {
		case <-term:
			terminated = true
		case <-time.After(time.Duration(min(c.State.Restarts, 10)) * 500 * time.Millisecond):
		}
		if terminated || stoppedByUser(c) {
			c.State.Status = container.Exited
			container.SaveState(c.ID, c.State)
			if c.Config.AutoRemove {
				removeSelf(c)
			}
			return code, nil
		}
	}
}

func removeSelf(c *container.Container) {
	syscall.Unmount(container.Dir(c.ID, "rootfs"), syscall.MNT_DETACH)
	syscall.Unmount(container.Dir(c.ID, "lower"), syscall.MNT_DETACH)
	if runtime.RemoveTree(container.Dir(c.ID)) == nil {
		c.Event("destroy")
	}
}

func runOnce(c *container.Container, rootfs string, attached bool, notify func(error)) (int, error) {
	goR, goW, err := os.Pipe()
	if err != nil {
		return 0, err
	}

	execR, execW, err := os.Pipe()
	if err != nil {
		return 0, err
	}
	defer execR.Close()
	cmd := exec.Command("/proc/self/exe", runtime.InitCommand, c.ID)
	cmd.ExtraFiles = []*os.File{goR, execW}
	flags := syscall.CLONE_NEWNS | syscall.CLONE_NEWPID | syscall.CLONE_NEWUTS | syscall.CLONE_NEWIPC | syscall.CLONE_NEWCGROUP
	if c.Config.PidOf != "" {
		flags &^= syscall.CLONE_NEWPID
	}
	if c.Config.OwnNetwork() {
		flags |= syscall.CLONE_NEWNET
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Cloneflags: uintptr(flags)}
	if dir, ok := runtime.PayloadCgroup(); ok {
		fd, err := unix.Open(dir, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
		if err != nil {
			return 0, fmt.Errorf("open container cgroup: %w", err)
		}
		defer unix.Close(fd)
		cmd.SysProcAttr.UseCgroupFD, cmd.SysProcAttr.CgroupFD = true, fd
	}

	streams, err := newStdio(c, rootfs, attached, cmd)
	if err != nil {
		return 0, err
	}
	defer streams.close()

	unix.CloseRange(3, math.MaxUint32, unix.CLOSE_RANGE_CLOEXEC)
	kills := runtime.OOMKills()
	if c.Config.PidOf != "" {
		err = runtime.StartInPIDNamespaceOf(cmd, c.Config.PidOf)
	} else {
		err = cmd.Start()
	}
	goR.Close()
	execW.Close()
	if err != nil {
		return 0, err
	}

	if c.Config.Network == "pasta" {
		pidFile := container.Dir(c.ID, "pasta.pid")
		defer runtime.StopPasta(pidFile)
		if err := runtime.StartPasta(cmd.Process.Pid, c.Config.Ports, false, c.Config.WantsHostGateway(), pidFile); err != nil {
			cmd.Process.Kill()
			cmd.Wait()
			return 0, err
		}
	}
	if len(c.Config.AllowNet) > 0 {
		relay, err := allownet.Start(cmd.Process.Pid, c.Config.AllowNet, streams.log.Event)
		if err != nil {
			cmd.Process.Kill()
			cmd.Wait()
			return 0, err
		}
		defer relay.Close()
	}
	if err := runtime.AttachNetworks(c, cmd.Process.Pid); err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		return 0, err
	}

	goW.Write([]byte{1})
	goW.Close()
	if msg, _ := io.ReadAll(execR); len(msg) > 0 {
		cmd.Wait()
		return 0, errors.New(string(msg))
	}

	c.State = container.State{Status: container.Running, ShimPid: os.Getpid(), Pid: cmd.Process.Pid,
		StartedAt: time.Now(), Restarts: c.State.Restarts}
	if err := container.SaveState(c.ID, c.State); err != nil {
		return 0, err
	}
	notify(nil)
	streams.log.Event("start " + strconv.Itoa(c.State.Restarts+1))
	c.Event("start")
	exited := make(chan struct{})
	defer close(exited)
	go monitorHealth(*c, exited)

	sigs := make(chan os.Signal, 8)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT, syscall.SIGUSR1, syscall.SIGUSR2)
	defer signal.Stop(sigs)
	go func() {
		for s := range sigs {
			cmd.Process.Signal(s)
		}
	}()

	code, err := exitCode(cmd.Wait())
	streams.code = code
	c.State.OOMKilled = runtime.OOMKills() > kills
	if err == nil {
		streams.log.Event("exit " + strconv.Itoa(code))
		if c.State.OOMKilled {
			c.Event("oom")
		}
		c.Event("die", "exitCode", strconv.Itoa(code))
	}
	return code, err
}

func exitCode(err error) (int, error) {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return 128 + int(ws.Signal()), nil
		}
		return exit.ExitCode(), nil
	}
	return 0, err
}

func stoppedByUser(c *container.Container) bool { return container.StoppedByUser(c.ID) }

func shouldRestart(c *container.Container, code int) bool {
	if stoppedByUser(c) {
		return false
	}
	if now, err := container.Load(c.ID); err == nil {
		c.Config.Restart, c.Config.Networks = now.Config.Restart, now.Config.Networks
	}
	policy, limit, _ := strings.Cut(c.Config.Restart, ":")
	switch policy {
	case "always", "unless-stopped":
		return true
	case "on-failure":
		max, _ := strconv.Atoi(limit)
		return code != 0 && (max == 0 || c.State.Restarts < max)
	}
	return false
}
