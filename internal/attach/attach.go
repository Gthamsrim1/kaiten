// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package attach

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"sync"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"golang.org/x/sys/unix"
)

const (
	Stdin  = 'i'
	Resize = 'r'
	Stdout = '1'
	Stderr = '2'
	Exit   = 'x'

	maxFrame = 64 << 10
	backlog  = 256
)

func WriteFrame(w io.Writer, kind byte, data []byte) error {
	b := binary.BigEndian.AppendUint32([]byte{kind}, uint32(len(data)))
	_, err := w.Write(append(b, data...))
	return err
}

func ReadFrame(r io.Reader) (byte, []byte, error) {
	var h [5]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(h[1:])
	if n > maxFrame {
		return 0, nil, fmt.Errorf("attach: frame of %d bytes", n)
	}
	data := make([]byte, n)
	_, err := io.ReadFull(r, data)
	return h[0], data, err
}

func address(id string) (string, func(), error) {
	dir, err := unix.Open(container.Dir(id), unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return "", nil, err
	}
	return "/proc/self/fd/" + strconv.Itoa(dir) + "/attach.sock", func() { unix.Close(dir) }, nil
}

func Dial(id string) (net.Conn, error) {
	addr, done, err := address(id)
	if err != nil {
		return nil, err
	}
	defer done()
	return net.Dial("unix", addr)
}

type frame struct {
	kind byte
	data []byte
}

type Hub struct {
	In     io.Writer
	Resize func(rows, cols uint16)

	mu      sync.Mutex
	clients map[net.Conn]chan frame
	wg      sync.WaitGroup
	ln      net.Listener
	closed  bool
}

func (h *Hub) Listen(id string) error {
	os.Remove(container.Dir(id, "attach.sock"))
	addr, done, err := address(id)
	if err != nil {
		return err
	}
	defer done()
	ln, err := net.Listen("unix", addr)
	if err != nil {
		return err
	}
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	h.ln, h.clients = ln, map[net.Conn]chan frame{}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			h.add(conn)
		}
	}()
	return nil
}

func (h *Hub) add(conn net.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		conn.Close()
		return
	}
	out := make(chan frame, backlog)
	h.clients[conn] = out
	h.wg.Go(func() {
		defer conn.Close()
		for f := range out {
			if WriteFrame(conn, f.kind, f.data) != nil {
				h.drop(conn)
				return
			}
		}
	})
	go h.receive(conn)
}

func (h *Hub) receive(conn net.Conn) {
	defer h.drop(conn)
	for {
		kind, data, err := ReadFrame(conn)
		if err != nil {
			return
		}
		switch {
		case kind == Stdin && h.In != nil:
			h.In.Write(data)
		case kind == Resize && h.Resize != nil && len(data) == 4:
			h.Resize(binary.BigEndian.Uint16(data), binary.BigEndian.Uint16(data[2:]))
		}
	}
}

func (h *Hub) drop(conn net.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if out, ok := h.clients[conn]; ok {
		delete(h.clients, conn)
		close(out)
	}
}

func (h *Hub) send(kind byte, p []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for conn, out := range h.clients {
		for rest := p; len(rest) > 0; {
			n := min(len(rest), maxFrame)
			select {
			case out <- frame{kind, append([]byte(nil), rest[:n]...)}:
				rest = rest[n:]
				continue
			default:
			}
			delete(h.clients, conn)
			close(out)
			conn.Close()
			break
		}
	}
}

func (h *Hub) Stream(kind byte) io.Writer { return stream{h, kind} }

type stream struct {
	h    *Hub
	kind byte
}

func (s stream) Write(p []byte) (int, error) {
	s.h.send(s.kind, p)
	return len(p), nil
}

func (h *Hub) Close(code int) {
	if h.ln == nil {
		return
	}
	h.ln.Close()
	h.send(Exit, []byte(strconv.Itoa(code)))
	h.mu.Lock()
	h.closed = true
	for conn, out := range h.clients {
		delete(h.clients, conn)
		close(out)
		conn.SetWriteDeadline(closeBy())
	}
	h.mu.Unlock()
	h.wg.Wait()
}
