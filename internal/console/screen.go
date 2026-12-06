// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package console

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/lazy"
	"github.com/Gthamsrim1/kaiten/internal/progress"
)

const holdMax = 4 << 20

type held struct {
	f    *os.File
	data []byte
}

type Screen struct {
	title   string
	hint    string
	mu      sync.Mutex
	tab     bool
	held    []held
	size    int
	dropped bool
	stop    chan struct{}
}

func NewScreen(title, hint string) *Screen { return &Screen{title: title, hint: hint} }

func (s *Screen) Writer(f *os.File) io.Writer {
	return writerFunc(func(p []byte) (int, error) { return s.write(f, p) })
}

type writerFunc func([]byte) (int, error)

func (w writerFunc) Write(p []byte) (int, error) { return w(p) }

func (s *Screen) write(f *os.File, p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.tab {
		return f.Write(p)
	}
	if s.size+len(p) > holdMax {
		s.dropped = true
		return len(p), nil
	}
	s.held = append(s.held, held{f, append([]byte(nil), p...)})
	s.size += len(p)
	return len(p), nil
}

func (s *Screen) Showing() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tab
}

func (s *Screen) Toggle() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tab {
		s.leaveLocked()
		return
	}
	s.tab, s.stop = true, make(chan struct{})
	os.Stdout.WriteString("\x1b[?1049h\x1b[?25l")
	s.drawLocked()
	go s.refresh(s.stop)
}

func (s *Screen) Leave() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tab {
		s.leaveLocked()
	}
}

func (s *Screen) leaveLocked() {
	close(s.stop)
	s.tab = false
	os.Stdout.WriteString("\x1b[?25h\x1b[?1049l")
	for _, h := range s.held {
		h.f.Write(h.data)
	}
	if s.dropped {
		fmt.Fprint(os.Stderr, "\r\n[kaiten: output while the pulls tab was open exceeded 4 MB; see kaiten logs]\r\n")
	}
	s.held, s.size, s.dropped = nil, 0, false
}

func (s *Screen) refresh(stop chan struct{}) {
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			s.mu.Lock()
			if s.tab {
				s.drawLocked()
			}
			s.mu.Unlock()
		}
	}
}

func (s *Screen) drawLocked() {
	var b strings.Builder
	b.WriteString("\x1b[H\x1b[2J")
	fmt.Fprintf(&b, "  \x1b[1mkaiten · pulls\x1b[0m  \x1b[2m%s\x1b[0m\r\n", s.title)
	fmt.Fprintf(&b, "  \x1b[2m%s\x1b[0m\r\n\r\n", s.hint)
	list := lazy.List()
	if len(list) == 0 {
		b.WriteString("  \x1b[2mno images are being pulled in the background\x1b[0m\r\n")
	}
	for _, p := range list {
		b.WriteString(pullLines(p))
	}
	os.Stdout.WriteString(b.String())
}

func pullLines(p lazy.Status) string {
	took := progress.Seconds(p.Updated.Sub(p.Started))
	switch {
	case p.State == "done":
		return fmt.Sprintf("  \x1b[38;5;114m●\x1b[0m %s\r\n    \x1b[2mcomplete · %s in %s\x1b[0m\r\n", p.Image, progress.Human(p.Total), took)
	case !p.Running():
		return fmt.Sprintf("  \x1b[31m✕\x1b[0m %s\r\n    \x1b[2m%s\x1b[0m\r\n", p.Image, p.Error)
	}
	return fmt.Sprintf("  \x1b[38;5;73m◐\x1b[0m %s\r\n    %s  %s of %s · %s\r\n", p.Image, bar(p.Done, p.Total, 28),
		progress.Human(p.Done), progress.Human(p.Total), progress.Seconds(time.Since(p.Started)))
}

func bar(done, total int64, width int) string {
	n := 0
	if total > 0 {
		n = int(int64(width) * min(done, total) / total)
	}
	return "\x1b[38;5;73m" + strings.Repeat("█", n) + "\x1b[2m" + strings.Repeat("░", width-n) + "\x1b[0m"
}
