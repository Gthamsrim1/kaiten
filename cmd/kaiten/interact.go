// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/logfile"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

func cmdExec(args []string) {
	cmd := newCommand("exec", "[OPTIONS] CONTAINER COMMAND [ARG...]")
	o := runtime.ExecOptions{}
	cmd.BoolVar(&o.Interactive, "i", false, "keep STDIN open")
	cmd.BoolVar(&o.Tty, "t", false, "allocate a pseudo-TTY")
	cmd.BoolVar(&o.Detach, "d", false, "run the command in the background")
	user := cmd.string("u,user", "", "username or UID[:GID]")
	wd := cmd.string("w,workdir", "", "working directory")
	env := cmd.list("e,env", "set environment variables")
	envFile := cmd.list("env-file", "read environment variables from a file")
	cmd.BoolVar(&o.Privileged, "privileged", false, "give the command all capabilities and no seccomp filter")
	rest := cmd.parse(args)
	if len(rest) < 2 {
		cmd.Usage()
		os.Exit(1)
	}
	c, err := container.Find(rest[0])
	if err != nil {
		fatal(err)
	}
	o.Cmd, o.User, o.WorkDir = rest[1:], *user, *wd
	if o.Env, err = container.MergeEnv(nil, *envFile, *env); err != nil {
		fatal(err)
	}
	code, err := runtime.Exec(c, o)
	if err != nil {
		fatal(err)
	}
	os.Exit(code)
}

func cmdLogs(args []string) {
	cmd := newCommand("logs", "[OPTIONS] CONTAINER")
	follow := cmd.bool("f,follow", "follow log output")
	tail := cmd.string("n,tail", "all", "number of lines to show from the end")
	stamps := cmd.bool("t,timestamps", "show timestamps, and when each run started and exited")
	since := cmd.string("since", "", "show logs since a time (RFC 3339) or a duration ago (e.g. 10m)")
	until := cmd.string("until", "", "show logs before a time (RFC 3339) or a duration ago")
	names := cmd.parse(args)
	if len(names) != 1 {
		cmd.Usage()
		os.Exit(1)
	}
	c, err := container.Find(names[0])
	if err != nil {
		fatal(err)
	}
	o := logfile.Options{Tail: -1, Follow: *follow, Events: *stamps,
		Done: func() bool { return !container.Alive(c.State.ShimPid, c.ID) }}
	if n, err := strconv.Atoi(*tail); err == nil {
		o.Tail = n
	} else if *tail != "all" {
		fatalf("invalid --tail %q", *tail)
	}
	if o.Since, err = parseTime(*since); err != nil {
		fatal(err)
	}
	if o.Until, err = parseTime(*until); err != nil {
		fatal(err)
	}
	stdout, stderr := bufio.NewWriter(os.Stdout), bufio.NewWriter(os.Stderr)
	defer stdout.Flush()
	defer stderr.Flush()
	err = logfile.Read(container.Dir(c.ID, "container.log"), o, func(e logfile.Entry) error {
		w := stdout
		if e.Stream == "stderr" {
			w = stderr
		}
		if *stamps && !e.Time.IsZero() {
			w.WriteString(e.Time.Local().Format(time.RFC3339Nano) + " ")
		}
		if e.Stream == logfile.Event {
			w.WriteString("── ")
		}
		w.Write(e.Line)
		if !e.Partial {
			w.WriteByte('\n')
		}
		if *follow {
			stdout.Flush()
			stderr.Flush()
		}
		return nil
	})
	if err != nil {
		fatal(err)
	}
}

func parseTime(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	if d, err := time.ParseDuration(s); err == nil {
		return time.Now().Add(-d), nil
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid time %q: use RFC 3339 (2006-01-02T15:04:05Z) or a duration such as 10m", s)
}
