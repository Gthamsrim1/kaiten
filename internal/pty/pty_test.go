// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pty

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/nstest"
	"golang.org/x/sys/unix"
)

func open(t *testing.T) (*os.File, *os.File) {
	t.Helper()
	dir := t.TempDir()
	if err := unix.Mount("devpts", dir, "devpts", 0, "newinstance,ptmxmode=0666,mode=0620"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { unix.Unmount(dir, unix.MNT_DETACH) })
	m, s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close(); s.Close() })
	return m, s
}

func TestOpenAndRaw(t *testing.T) {
	if !nstest.Inside(t, false) {
		return
	}
	m, s := open(t)
	if !IsTerminal(s) || !IsTerminal(m) {
		t.Fatal("pty ends are not terminals")
	}
	f, _ := os.CreateTemp(t.TempDir(), "x")
	if IsTerminal(f) {
		t.Error("regular file reported as terminal")
	}

	restore, err := MakeRaw(s)
	if err != nil {
		t.Fatal(err)
	}
	tio, _ := unix.IoctlGetTermios(int(s.Fd()), unix.TCGETS)
	if tio.Lflag&(unix.ECHO|unix.ICANON|unix.ISIG) != 0 {
		t.Error("raw mode left echo, canonical or signal processing on")
	}
	restore()
	tio, _ = unix.IoctlGetTermios(int(s.Fd()), unix.TCGETS)
	if tio.Lflag&unix.ICANON == 0 {
		t.Error("restore did not bring back canonical mode")
	}
	if _, err := MakeRaw(f); err == nil {
		t.Error("MakeRaw on a regular file succeeded")
	}
}

func TestAttachCopiesBothWays(t *testing.T) {
	if !nstest.Inside(t, false) {
		return
	}
	m, s := open(t)
	MakeRaw(s)
	var out bytes.Buffer
	done := make(chan struct{})
	go func() {
		Attach(m, strings.NewReader("typed\n"), &out)
		close(done)
	}()

	buf := make([]byte, 6)
	s.SetReadDeadline(time.Now().Add(2 * time.Second))
	if n, _ := s.Read(buf); string(buf[:n]) != "typed\n" {
		t.Errorf("container side read %q", buf[:n])
	}
	s.Write([]byte("output"))
	s.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Attach did not return after the slave closed")
	}
	if !strings.Contains(out.String(), "output") {
		t.Errorf("user side saw %q", out.String())
	}
}
