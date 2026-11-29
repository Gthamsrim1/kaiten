// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
)

type list []string

func (l *list) String() string     { return strings.Join(*l, ",") }
func (l *list) Set(v string) error { *l = append(*l, v); return nil }

type command struct {
	*flag.FlagSet
	usage string
}

func newCommand(name, usage string) *command {
	fs := flag.NewFlagSet(name, flag.ExitOnError)
	c := &command{FlagSet: fs, usage: usage}
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: kaiten %s %s\n\nOptions:\n", name, usage)
		fs.PrintDefaults()
	}
	return c
}

func (c *command) list(names, help string) *list {
	l := &list{}
	for _, n := range strings.Split(names, ",") {
		c.Var(l, n, help)
	}
	return l
}

func (c *command) bool(names, help string) *bool {
	b := new(bool)
	for _, n := range strings.Split(names, ",") {
		c.BoolVar(b, n, false, help)
	}
	return b
}

func (c *command) string(names, value, help string) *string {
	s := new(string)
	for _, n := range strings.Split(names, ",") {
		c.StringVar(s, n, value, help)
	}
	return s
}

func (c *command) int(names string, value int, help string) *int {
	i := new(int)
	for _, n := range strings.Split(names, ",") {
		c.IntVar(i, n, value, help)
	}
	return i
}

func (c *command) parse(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" || !strings.HasPrefix(a, "-") || a == "-" {
			out = append(out, args[i:]...)
			break
		}
		name := strings.TrimLeft(a, "-")
		if len(a) > 2 && a[1] != '-' && !strings.Contains(a, "=") && c.Lookup(name) == nil && c.allBool(name) {
			for _, r := range name {
				out = append(out, "-"+string(r))
			}
			continue
		}
		out = append(out, a)
		if f := c.Lookup(name); f != nil && !strings.Contains(a, "=") && !isBool(f) && i+1 < len(args) {
			i++
			out = append(out, args[i])
		}
	}
	c.Parse(out)
	return c.Args()
}

func (c *command) allBool(letters string) bool {
	for _, r := range letters {
		if f := c.Lookup(string(r)); f == nil || !isBool(f) {
			return false
		}
	}
	return true
}

func isBool(f *flag.Flag) bool {
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "kaiten:", err)
	os.Exit(1)
}

func fatalf(format string, args ...any) {
	fatal(fmt.Errorf(format, args...))
}
