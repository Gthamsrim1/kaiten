// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package console

import (
	"os"

	"github.com/Gthamsrim1/kaiten/internal/pty"
	"golang.org/x/sys/unix"
)

type Event int

const (
	Detach Event = iota + 1
	Watch
)

const ctrlP = 0x10

func Enabled() bool {
	return os.Getenv("KAITEN_NO_KEYS") == "" && pty.IsTerminal(os.Stdin) && pty.IsTerminal(os.Stdout)
}

type keys struct {
	prefix  bool
	pending bool
}

func (k *keys) feed(in []byte, tab bool) (forward []byte, events []Event) {
	for _, b := range in {
		switch {
		case tab || !k.prefix:
			switch b {
			case 'd', 'D':
				events = append(events, Detach)
			case 'w', 'W':
				events = append(events, Watch)
			case 'q', 0x1b:
				if tab {
					events = append(events, Watch)
				}
			}
		case k.pending:
			k.pending = false
			switch b {
			case 'd', 'D':
				events = append(events, Detach)
			case 'w', 'W':
				events = append(events, Watch)
			case ctrlP:
				forward = append(forward, ctrlP)
			default:
				forward = append(forward, ctrlP, b)
			}
		case b == ctrlP:
			k.pending = true
		default:
			forward = append(forward, b)
		}
	}
	return forward, events
}

func cbreak(f *os.File) (func(), error) {
	fd := int(f.Fd())
	old, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return nil, err
	}
	t := *old
	t.Lflag &^= unix.ICANON | unix.ECHO
	t.Cc[unix.VMIN], t.Cc[unix.VTIME] = 1, 0
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &t); err != nil {
		return nil, err
	}
	return func() { unix.IoctlSetTermios(fd, unix.TCSETS, old) }, nil
}

func Listen(screen *Screen) (<-chan Event, func()) {
	restore, err := cbreak(os.Stdin)
	if err != nil {
		return nil, func() {}
	}
	detach := make(chan Event, 1)
	go func() {
		k := &keys{}
		for b := range readInput() {
			_, events := k.feed(b, screen.Showing())
			for _, ev := range events {
				if ev == Watch {
					screen.Toggle()
				} else {
					detach <- ev
					return
				}
			}
		}
	}()
	return detach, func() { screen.Leave(); restore() }
}
