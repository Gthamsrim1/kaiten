// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/progress"
)

var colorful = func() bool {
	_, tty := progress.IsTTY(os.Stdout)
	return tty && os.Getenv("NO_COLOR") == ""
}()

func paint(code, s string) string {
	if !colorful || s == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func dimmed(s string) string { return paint("2", s) }
func accent(s string) string { return paint("1;38;5;209", s) }
func good(s string) string   { return paint("38;5;114", s) }
func warn(s string) string   { return paint("38;5;221", s) }
func bad(s string) string    { return paint("38;5;203", s) }
func cool(s string) string   { return paint("38;5;73", s) }

func width(s string) int {
	n, esc := 0, false
	for _, c := range s {
		switch {
		case c == '\x1b':
			esc = true
		case esc && c == 'm':
			esc = false
		case !esc:
			n++
		}
	}
	return n
}

func table(indent string, rows [][]string) {
	widths := map[int]int{}
	for _, r := range rows {
		for i, c := range r {
			widths[i] = max(widths[i], width(c))
		}
	}
	for _, r := range rows {
		var b strings.Builder
		b.WriteString(indent)
		for i, c := range r {
			b.WriteString(c)
			if i < len(r)-1 {
				b.WriteString(strings.Repeat(" ", widths[i]-width(c)+3))
			}
		}
		fmt.Println(strings.TrimRight(b.String(), " "))
	}
}

func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

func built(t time.Time) string {
	if t.Unix() <= 0 {
		return "unknown"
	}
	return ago(t) + " ago"
}

const banner = `
   ●─○─●─○─●─○─●   kaiten
   ╰─────────────╯  rootless containers, served on a revolving belt
`
