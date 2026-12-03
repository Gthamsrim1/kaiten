// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package shim

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/logfile"
	"github.com/Gthamsrim1/kaiten/internal/pty"
)

type stdio struct {
	log    *logfile.Writer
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
	stdout, stderr := log.Stream("stdout"), log.Stream("stderr")

	var out io.Writer = stdout
	if attached {
		out = io.MultiWriter(os.Stdout, stdout)
	}

	if c.Config.Tty {
		if s.master, s.slave, err = pty.Open(filepath.Join(rootfs, "dev", "pts")); err != nil {
			log.Close()
			return nil, err
		}
		cmd.Stdin, cmd.Stdout, cmd.Stderr = s.slave, s.slave, s.slave

		cmd.Env = append(os.Environ(), "KAITEN_PTY="+filepath.Base(s.slave.Name()))
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			var in io.Reader
			if attached && c.Config.Interactive {
				in = os.Stdin
			}
			if attached && pty.IsTerminal(os.Stdin) {
				pty.Attach(s.master, in, out)
			} else {
				if in != nil {
					go io.Copy(s.master, in)
				}
				io.Copy(out, s.master)
			}
		}()
		return s, nil
	}

	if attached && c.Config.Interactive {
		cmd.Stdin = os.Stdin
	}
	if attached {
		cmd.Stdout = io.MultiWriter(os.Stdout, stdout)
		cmd.Stderr = io.MultiWriter(os.Stderr, stderr)
	} else {
		cmd.Stdout, cmd.Stderr = stdout, stderr
	}
	return s, nil
}

func (s *stdio) close() {
	if s.slave != nil {
		s.slave.Close()
	}
	s.wg.Wait()
	if s.master != nil {
		s.master.Close()
	}
	s.log.Close()
}
