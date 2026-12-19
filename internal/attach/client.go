// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package attach

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

var (
	ErrDetached = errors.New("detached")
	ErrLost     = errors.New("the connection to the container was lost")
)

func closeBy() time.Time { return time.Now().Add(2 * time.Second) }

type Client struct {
	Conn     net.Conn
	In       io.Reader
	Terminal *os.File
}

func (c *Client) Run(stdout, stderr io.Writer) (int, error) {
	defer c.Conn.Close()
	input := make(chan []byte)
	stop := make(chan struct{})
	defer close(stop)
	result := make(chan error, 2)
	code := 0

	if c.Terminal != nil {
		winch := make(chan os.Signal, 1)
		signal.Notify(winch, syscall.SIGWINCH)
		defer signal.Stop(winch)
		c.resize(1)
		c.resize(0)
		go func() {
			for {
				select {
				case <-winch:
					c.resize(0)
				case <-stop:
					return
				}
			}
		}()
	}
	if c.In != nil {
		go read(c.In, input, stop)
		go func() {
			var k keys
			for {
				select {
				case b, ok := <-input:
					if !ok {
						return
					}
					if c.Terminal == nil {
						WriteFrame(c.Conn, Stdin, b)
						continue
					}
					forward, detach := k.feed(b)
					if len(forward) > 0 {
						WriteFrame(c.Conn, Stdin, forward)
					}
					if detach {
						result <- ErrDetached
						return
					}
				case <-stop:
					return
				}
			}
		}()
	}
	go func() {
		for {
			kind, data, err := ReadFrame(c.Conn)
			if err != nil {
				result <- ErrLost
				return
			}
			switch kind {
			case Stdout:
				stdout.Write(data)
			case Stderr:
				stderr.Write(data)
			case Exit:
				code, _ = strconv.Atoi(string(data))
				result <- nil
				return
			}
		}
	}()
	err := <-result
	return code, err
}

func (c *Client) resize(extra uint16) {
	ws, err := unix.IoctlGetWinsize(int(c.Terminal.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return
	}
	b := binary.BigEndian.AppendUint16(nil, ws.Row+extra)
	WriteFrame(c.Conn, Resize, binary.BigEndian.AppendUint16(b, ws.Col))
}

func read(r io.Reader, out chan<- []byte, stop <-chan struct{}) {
	defer close(out)
	buf := make([]byte, 4096)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			select {
			case out <- append([]byte(nil), buf[:n]...):
			case <-stop:
				return
			}
		}
		if err != nil {
			return
		}
	}
}

const (
	ctrlP = 0x10
	ctrlQ = 0x11
)

type keys struct{ held bool }

func (k *keys) feed(b []byte) (forward []byte, detach bool) {
	for _, c := range b {
		switch {
		case k.held && c == ctrlQ:
			return forward, true
		case k.held:
			forward, k.held = append(forward, ctrlP), c == ctrlP
			if !k.held {
				forward = append(forward, c)
			}
		case c == ctrlP:
			k.held = true
		default:
			forward = append(forward, c)
		}
	}
	return forward, false
}
