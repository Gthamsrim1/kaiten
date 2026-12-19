// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package diagnose

import (
	"strings"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/container"
)

func TestExplain(t *testing.T) {
	exited := func(code int) container.State { return container.State{Status: container.Exited, ExitCode: code} }
	oom := func(code int) container.State {
		s := exited(code)
		s.OOMKilled = true
		return s
	}
	failed := exited(125)
	failed.Error = `exec: "nope": executable file not found in $PATH`
	dead := exited(255)
	dead.Error = "the container's supervisor (shim) died"
	sick := container.State{Status: container.Running, Health: &container.Health{Status: container.Unhealthy, FailingStreak: 4, Log: []container.HealthResult{{ExitCode: 7, Output: "refused\n"}}}}

	for name, tc := range map[string]struct {
		state   container.State
		cfg     container.Config
		stopped bool
		tail    []string
		cause   string
		fix     string
	}{
		"never started":     {state: container.State{Status: container.Created}, cause: "never started", fix: "kaiten start c"},
		"memory limit":      {state: oom(137), cfg: container.Config{Memory: 64 << 20}, cause: "limit of 64m", fix: "-m 128m"},
		"host memory":       {state: oom(137), cause: "computer ran out of memory"},
		"child oom":         {state: oom(1), cfg: container.Config{Memory: 64 << 20}, cause: "One of its processes", fix: "-m 128m"},
		"killed, not oom":   {state: exited(137), cause: "not its memory limit"},
		"stopped":           {state: exited(143), stopped: true, cause: "You stopped it.", fix: "kaiten start c"},
		"ignored the stop":  {state: exited(137), cfg: container.Config{StopTimeout: 10}, stopped: true, cause: "did not react", fix: "--init"},
		"done":              {state: exited(0), cfg: container.Config{Cmd: []string{"/bin/migrate", "up"}}, cause: "migrate, finished"},
		"shell":             {state: exited(0), cfg: container.Config{Cmd: []string{"/bin/sh"}}, cause: "finished", fix: "-it"},
		"crash":             {state: exited(139), cause: "crashed"},
		"not found":         {state: failed, cause: "could not start", fix: "PATH"},
		"reboot":            {state: dead, cause: "supervisor", fix: "reboot"},
		"missing in script": {state: exited(127), cause: "does not exist"},
		"port":              {state: exited(1), tail: []string{"Error: listen EADDRINUSE: address already in use :::3000"}, cause: "port it listens on is taken", fix: "own port"},
		"last hint wins":    {state: exited(1), tail: []string{"connection refused", "open /x: no space left on device", "bye"}, cause: "disk is full", fix: "system df"},
		"no hint":           {state: exited(3), tail: []string{"bye"}, cause: "error code 3"},
		"unhealthy":         {state: sick, cause: "failed 4 times in a row. The last check returned 7: refused"},
	} {
		r := Explain(Facts{Container: &container.Container{Name: "c", Config: tc.cfg, State: tc.state}, Stopped: tc.stopped, Tail: tc.tail})
		if !strings.Contains(r.Cause, tc.cause) || !strings.Contains(r.Fix, tc.fix) {
			t.Errorf("%s: %+v", name, r)
		}
	}
}
