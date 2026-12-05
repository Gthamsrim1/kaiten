// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package progress

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

type State int

const (
	Pending State = iota
	Running
	Done
	Cached
	Failed
)

type Style int

const (
	Compose Style = iota
	Build
	Pull
)

type Row struct {
	b       *Board
	id      int
	name    string
	status  string
	info    string
	state   State
	start   time.Time
	end     time.Time
	tail    []string
	indent  bool
	cur     int64
	total   int64
	printed string
}

type Board struct {
	mu      sync.Mutex
	out     io.Writer
	fd      int
	tty     bool
	style   Style
	title   string
	start   time.Time
	rows    []*Row
	drawn   int
	stop    chan struct{}
	stopped chan struct{}
	frame   int
	result  State
	summary string
	after   []string
	held    *strings.Builder
	last    *Row
}

func IsTTY(w io.Writer) (int, bool) {
	f, ok := w.(*os.File)
	if !ok {
		return -1, false
	}
	if _, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS); err != nil {
		return -1, false
	}
	return int(f.Fd()), os.Getenv("KAITEN_PROGRESS") != "plain"
}

func New(out io.Writer, style Style, title string) *Board {
	b := Held(out, style, title)
	b.Show()
	return b
}

func Held(out io.Writer, style Style, title string) *Board {
	b := &Board{out: out, style: style, title: title, start: time.Now(), result: Running, held: &strings.Builder{}}
	b.fd, b.tty = IsTTY(out)
	return b
}

func (b *Board) Show() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.held == nil {
		return
	}
	buffered := b.held.String()
	b.held = nil
	if !b.tty && b.title != "" {
		fmt.Fprintln(b.out, "⟳ "+b.title)
	}
	fmt.Fprint(b.out, buffered)
	if b.tty {
		b.stop, b.stopped = make(chan struct{}), make(chan struct{})
		go b.loop()
	}
}

func (b *Board) TTY() bool { return b.tty }

func (b *Board) Add(name, status string) *Row { return b.add(name, status, false) }

func (b *Board) Sub(name, status string) *Row { return b.add(name, status, true) }

func (b *Board) add(name, status string, indent bool) *Row {
	b.mu.Lock()
	defer b.mu.Unlock()
	top := 0
	for _, r := range b.rows {
		if !r.indent {
			top++
		}
	}
	r := &Row{b: b, id: top + 1, name: name, status: status, indent: indent}
	b.rows = append(b.rows, r)
	return r
}

func (r *Row) Start(status string) {
	r.b.mu.Lock()
	r.state, r.status, r.start = Running, status, time.Now()
	r.b.mu.Unlock()
	r.b.emit(r, "start")
}

func (r *Row) Status(status string) {
	r.b.mu.Lock()
	r.status = status
	r.b.mu.Unlock()
	r.b.emit(r, "status")
}

func (r *Row) Info(info string) {
	r.b.mu.Lock()
	r.info = info
	r.b.mu.Unlock()
}

func (r *Row) Bytes(cur, total int64) {
	r.b.mu.Lock()
	r.cur, r.total = cur, total
	r.b.mu.Unlock()
}

func (r *Row) Log(line string) {
	line = strings.TrimRight(line, "\r\n")
	if i := strings.LastIndexByte(line, '\r'); i >= 0 {
		line = line[i+1:]
	}
	r.b.mu.Lock()
	r.tail = append(r.tail, line)
	if len(r.tail) > 6 {
		r.tail = r.tail[len(r.tail)-6:]
	}
	prefix := "  │ "
	if r.b.busy(r) {
		prefix += tag(r.name) + " "
	}
	if !r.b.tty && r.b.style == Build {
		r.b.last = r
	}
	r.b.mu.Unlock()
	if !r.b.tty && r.b.style == Build {
		r.b.write(prefix + line + "\n")
	}
}

func (r *Row) Finish(state State, status string) {
	r.b.mu.Lock()
	r.state, r.status, r.end = state, status, time.Now()
	if r.start.IsZero() {
		r.start = r.end
	}
	r.b.mu.Unlock()
	r.b.emit(r, "finish")
}

func (r *Row) Name() string { return r.name }

func (b *Board) busy(self *Row) bool {
	for _, r := range b.rows {
		if r != self && !r.indent && r.state == Running {
			return true
		}
	}
	return false
}

func tag(name string) string {
	if strings.HasPrefix(name, "[") {
		if i := strings.IndexByte(name, ']'); i > 0 {
			return name[:i+1]
		}
	}
	return name
}

func (r *Row) Tail() []string {
	r.b.mu.Lock()
	defer r.b.mu.Unlock()
	return append([]string(nil), r.tail...)
}

func (b *Board) Counts() (top, cached int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, r := range b.rows {
		if !r.indent {
			top++
			if r.state == Cached {
				cached++
			}
		}
	}
	return top, cached
}

func (b *Board) Done(ok bool, summary string, after ...string) {
	b.mu.Lock()
	b.summary, b.after = summary, after
	b.result = Done
	if !ok {
		b.result = Failed
	}
	b.mu.Unlock()
}

func (b *Board) Stop() {
	b.Show()
	if b.tty {
		close(b.stop)
		<-b.stopped
		b.render()
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.summary != "" {
		fmt.Fprintln(b.out, plainGlyph(b.result)+" "+b.summary)
	}
	for _, l := range b.after {
		fmt.Fprintln(b.out, l)
	}
}

func (b *Board) Printf(format string, args ...any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.held != nil {
		fmt.Fprintf(b.held, format, args...)
		return
	}
	if b.tty {
		b.clear()
	}
	fmt.Fprintf(b.out, format, args...)
}

func (b *Board) write(s string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.held != nil {
		b.held.WriteString(s)
		return
	}
	fmt.Fprint(b.out, s)
}

func (b *Board) emit(r *Row, event string) {
	if b.tty {
		return
	}
	b.mu.Lock()
	line := plainLine(b.style, r, event)
	if line == "" || line == r.printed {
		b.mu.Unlock()
		return
	}
	r.printed, b.last = line, r
	b.mu.Unlock()
	b.write(line + "\n")
}

func (b *Board) loop() {
	t := time.NewTicker(90 * time.Millisecond)
	defer t.Stop()
	defer close(b.stopped)
	for {
		select {
		case <-b.stop:
			return
		case <-t.C:
			b.render()
		}
	}
}

func (b *Board) render() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.frame++
	width, height := 100, 40
	if ws, err := unix.IoctlGetWinsize(b.fd, unix.TIOCGWINSZ); err == nil {
		if ws.Col > 0 {
			width = int(ws.Col)
		}
		if ws.Row > 0 {
			height = int(ws.Row)
		}
	}
	lines := clamp(frame(b, width), height, b.result == Running)
	var sb strings.Builder
	if b.drawn > 0 {
		fmt.Fprintf(&sb, "\x1b[%dA", b.drawn)
	}
	for _, l := range lines {
		sb.WriteString("\x1b[2K")
		sb.WriteString(fit(l, width))
		sb.WriteString("\n")
	}
	for i := len(lines); i < b.drawn; i++ {
		sb.WriteString("\x1b[2K\n")
	}
	if extra := b.drawn - len(lines); extra > 0 {
		fmt.Fprintf(&sb, "\x1b[%dA", extra)
	}
	b.drawn = len(lines)
	fmt.Fprint(b.out, sb.String())
}

func clamp(lines []string, height int, running bool) []string {
	keep := height - 1
	if !running || keep < 6 || len(lines) <= keep {
		return lines
	}
	return append(lines[:3:3], lines[len(lines)-(keep-3):]...)
}

func (b *Board) clear() {
	if b.drawn == 0 {
		return
	}
	fmt.Fprintf(b.out, "\x1b[%dA", b.drawn)
	for i := 0; i < b.drawn; i++ {
		fmt.Fprint(b.out, "\x1b[2K\n")
	}
	fmt.Fprintf(b.out, "\x1b[%dA", b.drawn)
	b.drawn = 0
}

func fit(s string, width int) string {
	if visible(s) <= width {
		return s
	}
	r := []rune(s)
	n := 0
	for i := 0; i < len(r); i++ {
		if r[i] == '\x1b' {
			for i < len(r) && r[i] != 'm' {
				i++
			}
			continue
		}
		n++
		if n >= width {
			return string(r[:i]) + "…" + reset
		}
	}
	return s
}

func visible(s string) int {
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
