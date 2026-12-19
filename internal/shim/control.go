// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package shim

import (
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/Gthamsrim1/kaiten/internal/runtime"
	"golang.org/x/sys/unix"
)

type terminal struct {
	mu       sync.Mutex
	off      bool
	detached atomic.Bool
	tty      *os.File
}

var (
	termOnce sync.Once
	term     *terminal
)

func controlled() *terminal {
	termOnce.Do(func() {
		fd, err := strconv.Atoi(os.Getenv(runtime.ControlEnv))
		if err != nil {
			return
		}
		os.Unsetenv(runtime.ControlEnv)
		signal.Ignore(syscall.SIGPIPE)
		term = &terminal{}
		term.tty, _ = os.Open("/dev/tty")
		go term.serve(os.NewFile(uintptr(fd), "control"))
	})
	return term
}

func (t *terminal) serve(ctl *os.File) {
	var b [1]byte
	for {
		if _, err := ctl.Read(b[:]); err != nil {
			t.detach()
			return
		}
		if b[0] == 'd' {
			t.detach()
			ctl.Write([]byte{'k'})
		}
	}
}

func (t *terminal) detach() {
	t.mu.Lock()
	t.off = true
	t.mu.Unlock()
	if !t.detached.Swap(true) {
		unix.Setsid()
		if t.tty != nil {
			t.tty.Close()
		}
	}
}

func (t *terminal) writer(w io.Writer) io.Writer { return &termWriter{t, w} }

type termWriter struct {
	t *terminal
	w io.Writer
}

func (w *termWriter) Write(p []byte) (int, error) {
	w.t.mu.Lock()
	defer w.t.mu.Unlock()
	if !w.t.off {
		if _, err := w.w.Write(p); err != nil {
			w.t.off = true
		}
	}
	return len(p), nil
}

func (t *terminal) stdin(cmd *exec.Cmd) (io.Writer, error) {
	pw, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	go func() {
		io.Copy(pw, os.Stdin)
		if !t.detached.Load() {
			pw.Close()
		}
	}()
	return pw, nil
}
