// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package console

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/pty"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
	"golang.org/x/sys/unix"
)

type result struct {
	code int
	err  error
}

func Run(c *container.Container) (int, error) {
	interactive := c.Config.Interactive
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return 0, err
	}
	ctl, ctlShim := os.NewFile(uintptr(pair[0]), "control"), os.NewFile(uintptr(pair[1]), "control")
	outR, outW, err := os.Pipe()
	if err != nil {
		return 0, err
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		return 0, err
	}
	inR, inW, err := os.Pipe()
	if err != nil {
		return 0, err
	}

	restore := func() {}
	if c.Config.Tty && interactive {
		restore, err = pty.MakeRaw(os.Stdin)
	} else if !interactive {
		restore, err = cbreak(os.Stdin)
	}
	if err != nil {
		return 0, err
	}
	defer restore()

	hint := "w back · d detach"
	if interactive {
		hint = "w or q back · d detach · while attached use Ctrl-P then w or d"
	}
	screen := NewScreen("attached to "+c.Name, hint)
	var copies sync.WaitGroup
	copies.Go(func() { io.Copy(screen.Writer(os.Stdout), outR) })
	copies.Go(func() { io.Copy(screen.Writer(os.Stderr), errR) })

	done := make(chan result, 1)
	go func() {
		code, err := runtime.StartWith(c, &runtime.Stdio{In: inR, Out: outW, Err: errW, Control: ctlShim})
		done <- result{code, err}
	}()
	input := readInput()
	k := &keys{prefix: interactive}
	for {
		select {
		case r := <-done:
			screen.Leave()
			outW.Close()
			errW.Close()
			waitTimeout(&copies, 2*time.Second)
			return r.code, r.err
		case b, ok := <-input:
			if !ok {
				input = nil
				inW.Close()
				continue
			}
			forward, events := k.feed(b, screen.Showing())
			if len(forward) > 0 && interactive {
				inW.Write(forward)
			}
			for _, ev := range events {
				if ev == Watch {
					screen.Toggle()
				} else if ev == Detach {
					return detach(c, ctl, screen, restore)
				}
			}
		}
	}
}

func detach(c *container.Container, ctl *os.File, screen *Screen, restore func()) (int, error) {
	ctl.Write([]byte{'d'})
	ctl.SetReadDeadline(time.Now().Add(2 * time.Second))
	var ack [1]byte
	ctl.Read(ack[:])
	screen.Leave()
	restore()
	fmt.Fprintf(os.Stderr, "\r\n\x1b[2m  ○ detached from %s · it keeps running · kaiten logs -f %s · kaiten stop %s\x1b[0m\n", c.Name, c.Name, c.Name)
	return 0, nil
}

func readInput() <-chan []byte {
	ch := make(chan []byte)
	go func() {
		defer close(ch)
		buf := make([]byte, 4096)
		for {
			n, err := os.Stdin.Read(buf)
			if n > 0 {
				ch <- append([]byte(nil), buf[:n]...)
			}
			if err != nil {
				return
			}
		}
	}()
	return ch
}

func waitTimeout(wg *sync.WaitGroup, d time.Duration) {
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(d):
	}
}
