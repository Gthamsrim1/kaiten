// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package progress

import (
	"fmt"
	"strings"
	"time"
)

var spin = []string{"◐", "◓", "◑", "◒"}

const (
	brand  = "\x1b[1;38;5;209m"
	orange = "\x1b[38;5;209m"
	green  = "\x1b[38;5;114m"
	teal   = "\x1b[38;5;73m"
	red    = "\x1b[38;5;203m"
	dim    = "\x1b[2m"
	bold   = "\x1b[1m"
	reset  = "\x1b[0m"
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

func Seconds(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}

func plainGlyph(s State) string {
	switch s {
	case Done:
		return "●"
	case Cached:
		return "◍"
	case Failed:
		return "✕"
	case Running:
		return "◐"
	}
	return "○"
}

func glyph(s State, frame int) string {
	switch s {
	case Done:
		return green + "●" + reset
	case Cached:
		return teal + "◍" + reset
	case Failed:
		return red + "✕" + reset
	case Running:
		return orange + spin[frame%len(spin)] + reset
	}
	return dim + "○" + reset
}

func plainLine(style Style, r *Row, event string) string {
	switch style {
	case Build:
		if r.indent {
			if r.state == Done {
				return "  ● " + r.name
			}
			return ""
		}
		who := ""
		if event != "start" && (r.b.busy(r) || r.b.last != r) {
			who = tag(r.name) + " "
		}
		switch {
		case event == "start":
			return "▸ " + r.name
		case r.state == Cached:
			return "  ◍ " + who + "reused"
		case r.state == Failed:
			return "  ✕ " + who + r.status
		case r.state == Done:
			return "  ● " + who + "done in " + Seconds(r.elapsed())
		}
		return ""
	case Pull:
		switch r.state {
		case Done:
			if r.status == OnDemand {
				return "● " + r.name + "  " + OnDemand
			}
			return fmt.Sprintf("● %s  %s fetched", r.name, human(r.total))
		case Cached:
			return "◍ " + r.name + "  already here"
		case Failed:
			return "✕ " + r.name + "  " + r.status
		}
		return ""
	}
	if r.status == "" {
		return ""
	}
	indent := ""
	if r.indent {
		indent = "  "
	}
	line := fmt.Sprintf("%s%s %s  %s", indent, plainGlyph(r.state), r.name, r.status)
	if r.info != "" {
		line += "  " + r.info
	}
	return line
}

func frame(b *Board, width int) []string {
	lines := []string{header(b, width)}
	if b.result == Running {
		lines = append(lines, belt(b, width))
	}
	lines = append(lines, "")
	switch b.style {
	case Build:
		lines = append(lines, buildRows(b)...)
	case Pull:
		lines = append(lines, pullRows(b)...)
	default:
		lines = append(lines, composeRows(b)...)
	}
	if b.result != Running {
		if b.summary != "" {
			lines = append(lines, "", " "+glyph(b.result, 0)+" "+bold+b.summary+reset)
		}
		for _, l := range b.after {
			lines = append(lines, dim+l+reset)
		}
	}
	return lines
}

func header(b *Board, width int) string {
	g := glyph(b.result, b.frame)
	left := fmt.Sprintf(" %skaiten%s %s %s", brand, reset, g, b.title)
	clock := dim + Seconds(time.Since(b.start)) + reset
	pad := max(width-visible(left)-visible(clock)-2, 2)
	return left + strings.Repeat(" ", pad) + clock
}

func belt(b *Board, width int) string {
	var plates []*Row
	done := 0
	for _, r := range b.rows {
		if !r.indent {
			plates = append(plates, r)
			if r.state == Done || r.state == Cached {
				done++
			}
		}
	}
	w := min(max(width-16, 24), 72)
	cells := make([]string, w)
	for i := range cells {
		if (i+b.frame)%6 == 0 {
			cells[i] = dim + "╍" + reset
		} else {
			cells[i] = dim + "─" + reset
		}
	}
	if n := len(plates); n > 0 {
		show := plates
		if limit := w / 3; n > limit {
			show = plates[n-limit:]
		}
		step := w / len(show)
		for i, r := range show {
			pos := (i*step + b.frame/2) % w
			cells[w-1-pos] = glyph(r.state, b.frame)
		}
	}
	return fmt.Sprintf("  %s %s%d/%d%s", strings.Join(cells, ""), dim, done, len(plates), reset)
}

func buildRows(b *Board) []string {
	var lines []string
	for _, r := range b.rows {
		if r.indent {
			lines = append(lines, fmt.Sprintf("     %s %s%s%s", glyph(r.state, b.frame), dim, r.name, reset))
			continue
		}
		right := dim + Seconds(r.elapsed()) + reset
		switch r.state {
		case Cached:
			right = teal + "reused" + reset
		case Pending:
			right = ""
		}
		lines = append(lines, fmt.Sprintf("  %s %-64s %s", glyph(r.state, b.frame), r.name, right))
		if r.state == Running {
			for _, t := range r.tail {
				lines = append(lines, dim+"    ┊ "+t+reset)
			}
		}
	}
	return lines
}

func pullRows(b *Board) []string {
	var lines []string
	for _, r := range b.rows {
		right := dim + r.status + reset
		switch r.state {
		case Running:
			if r.total > 0 {
				right = meter(r.cur, r.total) + dim + fmt.Sprintf("  %s / %s", human(r.cur), human(r.total)) + reset
			}
		case Done:
			right = dim + human(r.total) + " fetched" + reset
			if r.status == OnDemand {
				right = teal + OnDemand + reset
			}
		case Cached:
			right = teal + "already here" + reset
		}
		lines = append(lines, fmt.Sprintf("  %s %s  %s", glyph(r.state, b.frame), r.name, right))
	}
	return lines
}

func composeRows(b *Board) []string {
	nameWidth := 0
	for _, r := range b.rows {
		nameWidth = max(nameWidth, len([]rune(r.name)))
	}
	var lines []string
	for _, r := range b.rows {
		indent := "  "
		if r.indent {
			indent = "     "
		}
		status := r.status
		color := dim
		switch r.state {
		case Done:
			color = green
		case Cached:
			color = teal
		case Failed:
			color = red
		case Running:
			color = orange
		}
		line := fmt.Sprintf("%s%s %-*s  %s%-22s%s", indent, glyph(r.state, b.frame), nameWidth, r.name, color, status, reset)
		if r.info != "" {
			line += dim + r.info + reset
		}
		lines = append(lines, line)
	}
	return lines
}

func meter(cur, total int64) string {
	const width = 24
	full := int(float64(cur) / float64(total) * width * 8)
	full = min(max(full, 0), width*8)
	parts := []string{"", "▏", "▎", "▍", "▌", "▋", "▊", "▉"}
	s := strings.Repeat("█", full/8)
	if full/8 < width {
		s += parts[full%8]
	}
	pad := width - len([]rune(s))
	return orange + s + reset + dim + strings.Repeat("·", max(pad, 0)) + reset
}

func human(n int64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.2f GB", float64(n)/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	case n >= 1e3:
		return fmt.Sprintf("%.1f kB", float64(n)/1e3)
	}
	return fmt.Sprintf("%d B", n)
}

func Human(n int64) string { return human(n) }
