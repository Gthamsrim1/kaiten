// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dockerapi

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"net/http"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

type execJob struct {
	ID, Container string
	Opts          runtime.ExecOptions
	Running, Done bool
	ExitCode      int
}

func (s *Server) execCreate(w http.ResponseWriter, r *http.Request, c *container.Container) {
	var b struct {
		Cmd, Env         []string
		User, WorkingDir string
		Privileged, Tty  bool
	}
	if !decode(w, r, &b) {
		return
	}
	if len(b.Cmd) == 0 {
		fail(w, http.StatusBadRequest, "no command given")
		return
	}
	if c.State.Status != container.Running {
		fail(w, http.StatusConflict, "container "+c.Name+" is not running")
		return
	}
	id := make([]byte, 32)
	rand.Read(id)
	job := &execJob{ID: hex.EncodeToString(id), Container: c.ID,
		Opts: runtime.ExecOptions{Cmd: b.Cmd, Env: b.Env, User: b.User, WorkDir: b.WorkingDir, Privileged: b.Privileged}}
	s.mu.Lock()
	s.execs[job.ID] = job
	s.mu.Unlock()
	reply(w, http.StatusCreated, map[string]string{"Id": job.ID})
}

func (s *Server) exec(w http.ResponseWriter, r *http.Request, id, action string) {
	s.mu.Lock()
	job, ok := s.execs[id]
	var snapshot execJob
	if ok {
		snapshot = *job
	}
	s.mu.Unlock()
	if !ok {
		fail(w, http.StatusNotFound, "no such exec instance: "+id)
		return
	}
	switch action {
	case "json":
		var code any
		if snapshot.Done {
			code = snapshot.ExitCode
		}
		reply(w, http.StatusOK, map[string]any{"ID": id, "ContainerID": snapshot.Container, "Running": snapshot.Running,
			"ExitCode": code, "OpenStdin": false, "Pid": 0,
			"ProcessConfig": map[string]any{"entrypoint": snapshot.Opts.Cmd[0], "arguments": snapshot.Opts.Cmd[1:]}})
	case "resize":
		w.WriteHeader(http.StatusOK)
	case "start":
		s.execStart(w, r, job)
	default:
		fail(w, http.StatusNotFound, "kaiten does not support exec "+action)
	}
}

func (s *Server) execStart(w http.ResponseWriter, r *http.Request, job *execJob) {
	var b struct{ Detach bool }
	if !decode(w, r, &b) {
		return
	}
	c, err := container.Load(job.Container)
	if err != nil {
		failErr(w, err)
		return
	}
	s.mu.Lock()
	if job.Running || job.Done {
		s.mu.Unlock()
		fail(w, http.StatusConflict, "exec "+job.ID+" has already run")
		return
	}
	job.Running = true
	opts := job.Opts
	s.mu.Unlock()
	finish := func(code int, err error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		job.Running, job.Done, job.ExitCode = false, true, code
		if err != nil && code == 0 {
			job.ExitCode = 126
		}
	}
	if b.Detach {
		opts.Output = io.Discard
		go func() { finish(runtime.Exec(c, opts)) }()
		w.WriteHeader(http.StatusOK)
		return
	}
	conn, rw, ok := hijack(w, r, false)
	if !ok {
		finish(126, nil)
		return
	}
	defer conn.Close()
	stdout, stderr := writers(rw, false, func() { rw.Flush() })
	opts.Output = stdout
	code, err := runtime.Exec(c, opts)
	if err != nil {
		stderr.Write([]byte(err.Error() + "\n"))
	}
	finish(code, err)
	rw.Flush()
}
