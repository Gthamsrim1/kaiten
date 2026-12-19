// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package attach

import (
	"bytes"
	"net"
	"os"
	"strings"

	"testing"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
)

func listen(t *testing.T, h *Hub) {
	t.Helper()
	t.Setenv("KAITEN_ROOT", t.TempDir())
	os.MkdirAll(container.Dir("c"), 0o755)
	if err := h.Listen("c"); err != nil {
		t.Fatal(err)
	}
}

func dial(t *testing.T, h *Hub) net.Conn {
	t.Helper()
	h.mu.Lock()
	before := len(h.clients)
	h.mu.Unlock()
	conn, err := Dial("c")
	if err != nil {
		t.Fatal(err)
	}
	for range 200 {
		h.mu.Lock()
		n := len(h.clients)
		h.mu.Unlock()
		if n > before {
			return conn
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("client never registered")
	return nil
}

type syncBuffer struct {
	b chan []byte
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.b <- append([]byte(nil), p...)
	return len(p), nil
}

func TestAttachCarriesInputOutputAndExitCode(t *testing.T) {
	in := &syncBuffer{b: make(chan []byte, 10)}
	h := &Hub{In: in}
	listen(t, h)
	conn := dial(t, h)
	go func() {
		got := <-in.b
		h.Stream(Stdout).Write(append([]byte("echo "), got...))
		h.Stream(Stderr).Write([]byte("warn"))
		h.Close(7)
	}()
	var out, errs bytes.Buffer
	code, err := (&Client{Conn: conn, In: strings.NewReader("hi")}).Run(&out, &errs)
	if code != 7 || err != nil || out.String() != "echo hi" || errs.String() != "warn" {
		t.Errorf("code %d, err %v, out %q, stderr %q", code, err, out.String(), errs.String())
	}
	if _, err := Dial("c"); err == nil {
		t.Error("attached to a container that exited")
	}
}

func TestSlowClientDoesNotBlockTheContainer(t *testing.T) {
	h := &Hub{}
	listen(t, h)
	dial(t, h)
	done := make(chan struct{})
	go func() {
		chunk := make([]byte, 100<<10)
		for range 2 * backlog {
			h.Stream(Stdout).Write(chunk)
		}
		h.Close(0)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("a client that does not read blocked the container's output")
	}
}

func TestOversizedFrameIsRefused(t *testing.T) {
	if _, _, err := ReadFrame(bytes.NewReader([]byte{Stdin, 0xff, 0xff, 0xff, 0xff})); err == nil {
		t.Error("a 4 GB frame was accepted")
	}
}

func TestDetachKeys(t *testing.T) {
	for in, want := range map[string]struct {
		forward string
		detach  bool
	}{
		"ls\r":         {"ls\r", false},
		"a\x10\x11b":   {"a", true},
		"\x10x":        {"\x10x", false},
		"\x10\x10\x11": {"\x10", true},
		"\x11":         {"\x11", false},
	} {
		var k keys
		var forward []byte
		detach := false
		for i := 0; i < len(in) && !detach; i++ {
			var f []byte
			f, detach = k.feed([]byte{in[i]})
			forward = append(forward, f...)
		}
		if string(forward) != want.forward || detach != want.detach {
			t.Errorf("%q: forwarded %q, detach %v", in, forward, detach)
		}
	}
}
