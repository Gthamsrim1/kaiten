// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"os/exec"
	goruntime "runtime"
	"runtime/debug"
	"strings"

	"golang.org/x/sys/unix"
)

func cmdVersion(args []string) {
	cmd := newCommand("version", "[--short]")
	short := cmd.bool("short", "print only the version number")
	cmd.parse(args)
	fmt.Println("kaiten", version)
	if *short {
		return
	}
	row := func(k, v string) { fmt.Printf("  %-11s %s\n", k, v) }
	if info, ok := debug.ReadBuildInfo(); ok {
		vcs := map[string]string{}
		for _, s := range info.Settings {
			vcs[s.Key] = s.Value
		}
		if rev := vcs["vcs.revision"]; rev != "" {
			rev = rev[:min(len(rev), 12)]
			if vcs["vcs.modified"] == "true" {
				rev += " (modified)"
			}
			row("commit", rev)
		}
		if t := vcs["vcs.time"]; t != "" {
			row("commit date", t)
		}
	}
	row("go", goruntime.Version()+" "+goruntime.GOOS+"/"+goruntime.GOARCH)
	var u unix.Utsname
	if unix.Uname(&u) == nil {
		row("kernel", unix.ByteSliceToString(u.Release[:]))
	}
	row("pasta", toolVersion("pasta", "--version"))
	row("nsenter", toolVersion("nsenter", "--version"))
}

func toolVersion(name string, args ...string) string {
	out, err := exec.Command(name, args...).Output()
	if err != nil {
		if _, lerr := exec.LookPath(name); lerr != nil {
			return "not installed"
		}
		return "unknown"
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return line
}
