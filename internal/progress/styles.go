// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package progress

import (
	"fmt"
	"strings"
	"time"
)

var spinner = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

const (
	green = "\x1b[32m"
	red   = "\x1b[31m"
	blue  = "\x1b[34m"
	dim   = "\x1b[2m"
	reset = "\x1b[0m"
)

func (r *Row) elapsed() time.Duration {
	if r.start.IsZero() {
		return 0
	}
	if r.end.IsZero() {
		return time.Since(r.start)
	}
	return r.end.Sub(r.start)
}

func seconds(d time.Duration) string { return fmt.Sprintf("%.1fs", d.Seconds()) }

func plainLine(style Style, r *Row, event string) string {
	switch style {
	case Build:
		if r.indent {
			if r.state == Done {
				return fmt.Sprintf("#%d %s done", r.parent, r.name)
			}
			return ""
		}
		switch {
		case event == "start":
			return fmt.Sprintf("#%d %s", r.id, r.name)
		case r.state == Cached:
			return fmt.Sprintf("#%d %s\n#%d CACHED", r.id, r.name, r.id)
		case r.state == Failed:
			return fmt.Sprintf("#%d ERROR: %s", r.id, r.status)
		case r.state == Done && r.start.Equal(r.end):
			return fmt.Sprintf("#%d %s\n#%d DONE 0.0s", r.id, r.name, r.id)
		case r.state == Done:
			return fmt.Sprintf("#%d DONE %.1fs", r.id, r.elapsed().Seconds())
		}
		return ""
	case Pull:
		return r.name + ": " + r.status
	}
	return fmt.Sprintf(" %s  %s", r.name, r.status)
}

func frame(b *Board, width int) []string {
	switch b.style {
	case Build:
		return buildFrame(b)
	case Pull:
		return pullFrame(b)
	}
	return composeFrame(b)
}

func composeFrame(b *Board) []string {
	done := 0
	for _, r := range b.rows {
		if r.state == Done || r.state == Cached {
			done++
		}
	}
	lines := []string{fmt.Sprintf("%s[+] %s %d/%d%s", blue, b.title, done, len(b.rows), reset)}
	nameWidth := 0
	for _, r := range b.rows {
		nameWidth = max(nameWidth, len(r.name)+boolInt(r.indent)*2)
	}
	for _, r := range b.rows {
		glyph := spinner[b.frame%len(spinner)]
		color := blue
		switch r.state {
		case Done, Cached:
			glyph, color = "✔", green
		case Failed:
			glyph, color = "✘", red
		case Pending:
			glyph = " "
		}
		indent := ""
		if r.indent {
			indent = "  "
		}
		name := indent + r.name
		lines = append(lines, fmt.Sprintf(" %s%s%s %-*s %-14s %s%6s%s", color, glyph, reset, nameWidth, name, r.status, dim, seconds(r.elapsed()), reset))
	}
	return lines
}

func buildFrame(b *Board) []string {
	done := 0
	for _, r := range b.rows {
		if r.state == Done || r.state == Cached {
			done++
		}
	}
	lines := []string{fmt.Sprintf("%s[+] Building %.1fs (%d/%d)%s", blue, time.Since(b.start).Seconds(), done, len(b.rows), reset)}
	for _, r := range b.rows {
		prefix := " => "
		if r.indent {
			prefix = " => => "
		}
		name := r.name
		switch r.state {
		case Cached:
			name = "CACHED " + name
		case Failed:
			name = red + "ERROR " + name + reset
		}
		color := ""
		if r.state == Done || r.state == Cached {
			color = blue
		}
		lines = append(lines, fmt.Sprintf("%s%s%-70s %6s%s", color, prefix, name, seconds(r.elapsed()), reset))
		if r.state == Running {
			for _, t := range r.tail {
				lines = append(lines, dim+" => => # "+t+reset)
			}
		}
	}
	return lines
}

func pullFrame(b *Board) []string {
	var lines []string
	if b.title != "" {
		lines = append(lines, b.title)
	}
	for _, r := range b.rows {
		line := r.name + ": " + r.status
		if r.state == Running && r.total > 0 {
			line += " " + bar(r.cur, r.total) + fmt.Sprintf("  %s/%s", human(r.cur), human(r.total))
		}
		lines = append(lines, line)
	}
	return lines
}

func bar(cur, total int64) string {
	const width = 50
	n := int(float64(cur) / float64(total) * width)
	n = min(max(n, 0), width)
	if n == width {
		return "[" + strings.Repeat("=", width) + "]"
	}
	return "[" + strings.Repeat("=", n) + ">" + strings.Repeat(" ", width-n-1) + "]"
}

func human(n int64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.2fGB", float64(n)/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.2fMB", float64(n)/1e6)
	case n >= 1e3:
		return fmt.Sprintf("%.2fkB", float64(n)/1e3)
	}
	return fmt.Sprintf("%dB", n)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
