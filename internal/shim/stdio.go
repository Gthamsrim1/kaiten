// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package shim

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"

	"github.com/Gthamsrim1/kaiten/internal/attach"
	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/logfile"
	"github.com/Gthamsrim1/kaiten/internal/pty"
	"golang.org/x/sys/unix"
)

type stdio struct {
	log    *logfile.Writer
	hub    attach.Hub
	code   int
	master *os.File
	slave  *os.File
	wg     sync.WaitGroup
}

func newStdio(c *container.Container, rootfs string, attached bool, cmd *exec.Cmd) (*stdio, error) {
	log, err := logfile.Open(container.Dir(c.ID, "container.log"), c.Config.LogMaxSize, c.Config.LogMaxFiles)
	if err != nil {
		return nil, err
	}
	s := &stdio{log: log}
	stdout := io.MultiWriter(log.Stream("stdout"), s.hub.Stream(attach.Stdout))
	stderr := io.MultiWriter(log.Stream("stderr"), s.hub.Stream(attach.Stderr))

	var t *terminal
	if attached {
		t = controlled()
	}
	termOut, termErr := io.Writer(os.Stdout), io.Writer(os.Stderr)
	if t != nil {
		termOut, termErr = t.writer(os.Stdout), t.writer(os.Stderr)
	}
	out := stdout
	if attached {
		out = io.MultiWriter(termOut, stdout)
	}

	if c.Config.Tty {
		if s.master, s.slave, err = pty.Open(filepath.Join(rootfs, "dev", "pts")); err != nil {
			log.Close()
			return nil, err
		}
		cmd.Stdin, cmd.Stdout, cmd.Stderr = s.slave, s.slave, s.slave

		cmd.Env = append(os.Environ(), "KAITEN_PTY="+filepath.Base(s.slave.Name()))
		s.hub.Resize = func(rows, cols uint16) {
			unix.IoctlSetWinsize(int(s.master.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: rows, Col: cols})
		}
		if c.Config.Interactive {
			s.hub.In = s.master
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			var in io.Reader
			if attached && c.Config.Interactive {
				in = os.Stdin
			}
			if t != nil {
				pty.AttachTerm(s.master, in, out, t.tty, false)
			} else if attached && pty.IsTerminal(os.Stdin) {
				pty.Attach(s.master, in, out)
			} else {
				if in != nil {
					go io.Copy(s.master, in)
				}
				io.Copy(out, s.master)
			}
		}()
		return s, s.listen(c)
	}

	if c.Config.Interactive {
		switch {
		case !attached:
			s.hub.In, err = cmd.StdinPipe()
		case t == nil:
			cmd.Stdin = os.Stdin
		default:
			s.hub.In, err = t.stdin(cmd)
		}
		if err != nil {
			log.Close()
			return nil, err
		}
	}
	if attached {
		cmd.Stdout = io.MultiWriter(termOut, stdout)
		cmd.Stderr = io.MultiWriter(termErr, stderr)
	} else {
		cmd.Stdout, cmd.Stderr = stdout, stderr
	}
	return s, s.listen(c)
}

func (s *stdio) listen(c *container.Container) error {
	if err := s.hub.Listen(c.ID); err != nil {
		s.log.Close()
		return fmt.Errorf("attach socket: %w", err)
	}
	return nil
}

func (s *stdio) close() {
	if s.slave != nil {
		s.slave.Close()
	}
	s.wg.Wait()
	s.hub.Close(s.code)
	if s.master != nil {
		s.master.Close()
	}
	s.log.Close()
}
