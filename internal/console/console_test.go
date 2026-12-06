// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package console

import (
	"os"
	"slices"
	"testing"
)

func TestBareKeysDetachAndWatch(t *testing.T) {
	k := &keys{}
	fwd, ev := k.feed([]byte("xwd"), false)
	if len(fwd) != 0 || !slices.Equal(ev, []Event{Watch, Detach}) {
		t.Fatalf("forward %q events %v", fwd, ev)
	}
}

func TestPrefixKeysPassEverythingElseThrough(t *testing.T) {
	k := &keys{prefix: true}
	fwd, ev := k.feed([]byte{'l', 's', ctrlP}, false)
	if string(fwd) != "ls" || len(ev) != 0 {
		t.Fatalf("forward %q events %v", fwd, ev)
	}
	fwd, ev = k.feed([]byte{'w', 'd', ctrlP, ctrlP, ctrlP, 'x'}, false)
	if !slices.Equal(fwd, []byte{'d', ctrlP, ctrlP, 'x'}) || !slices.Equal(ev, []Event{Watch}) {
		t.Fatalf("forward %q events %v", fwd, ev)
	}
	if _, ev = k.feed([]byte{ctrlP, 'd'}, false); !slices.Equal(ev, []Event{Detach}) {
		t.Fatalf("events %v", ev)
	}
}

func TestTabTakesKeysEvenWithPrefix(t *testing.T) {
	k := &keys{prefix: true}
	fwd, ev := k.feed([]byte{'q', 'z'}, true)
	if len(fwd) != 0 || !slices.Equal(ev, []Event{Watch}) {
		t.Fatalf("forward %q events %v", fwd, ev)
	}
}

func TestOutputIsHeldWhileTheTabIsOpen(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	r, w, _ := os.Pipe()
	stdout := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = stdout }()
	out, _ := os.CreateTemp(t.TempDir(), "out")
	s := NewScreen("t", "h")
	s.Toggle()
	s.Writer(out).Write([]byte("while hidden\n"))
	if data, _ := os.ReadFile(out.Name()); len(data) != 0 {
		t.Fatal("output reached the terminal while the tab was open")
	}
	s.Toggle()
	w.Close()
	r.Close()
	if data, _ := os.ReadFile(out.Name()); string(data) != "while hidden\n" {
		t.Fatalf("held output after leaving the tab: %q", data)
	}
}
