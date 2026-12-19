// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/diagnose"
	"github.com/Gthamsrim1/kaiten/internal/logfile"
)

func cmdWhy(args []string) {
	cmd := newCommand("why", "CONTAINER [CONTAINER...]")
	names := cmd.parse(args)
	if len(names) == 0 {
		cmd.Usage()
		os.Exit(1)
	}
	for _, n := range names {
		c, err := container.Find(n)
		if err != nil {
			fatal(err)
		}
		tail := logTail(c, 10)
		r := diagnose.Explain(diagnose.Facts{Container: c, Stopped: container.StoppedByUser(c.ID), Tail: tail})
		fmt.Println()
		fmt.Println(" ", accent(c.Name), state(c)+ranFor(c))
		fmt.Println("   ", r.Cause)
		if r.Fix != "" {
			fmt.Println("   ", good("try"), r.Fix)
		}
		if len(tail) > 0 {
			fmt.Println(dimmed("    last output"))
			for _, l := range tail {
				fmt.Println(dimmed("    │ ") + l)
			}
		}
	}
	fmt.Println()
}

func ranFor(c *container.Container) string {
	s := c.State
	if s.Status != container.Exited || s.StartedAt.IsZero() || s.FinishedAt.Before(s.StartedAt) {
		return ""
	}
	return dimmed(fmt.Sprintf(" · ran for %s", s.FinishedAt.Sub(s.StartedAt).Round(100*time.Millisecond)))
}

func logTail(c *container.Container, n int) []string {
	var out []string
	logfile.Read(container.Dir(c.ID, "container.log"), logfile.Options{Tail: n}, func(e logfile.Entry) error {
		out = append(out, printable(string(e.Line)))
		return nil
	})
	return out
}

var escapes = regexp.MustCompile(`\x1b(\[[0-9;?]*[ -/]*[@-~]|\][^\x07\x1b]*(\x07|\x1b\\)?|.)`)

func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\t' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, escapes.ReplaceAllString(s, ""))
}
