// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package home

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDirPrecedence(t *testing.T) {
	t.Setenv("KAITEN_ROOT", "")
	t.Setenv("XDG_DATA_HOME", "/xdg")
	if Dir() != "/xdg/kaiten" {
		t.Errorf("XDG: %s", Dir())
	}
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HOME", "/home/u")
	if Dir() != "/home/u/.local/share/kaiten" {
		t.Errorf("default: %s", Dir())
	}
	t.Setenv("KAITEN_ROOT", "/data/k")
	if Dir() != "/data/k" || Path("a", "b") != "/data/k/a/b" {
		t.Errorf("KAITEN_ROOT: %s %s", Dir(), Path("a", "b"))
	}
}

func TestJSONRoundTrip(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	p := Path("deep", "dir", "x.json")
	if err := WriteJSON(p, map[string]int{"a": 1}); err != nil {
		t.Fatal(err)
	}
	var got map[string]int
	if err := ReadJSON(p, &got); err != nil || got["a"] != 1 {
		t.Fatalf("read back %v %v", got, err)
	}
	if _, err := os.Stat(p + ".tmp"); !os.IsNotExist(err) {
		t.Error("temporary file left behind")
	}
	if err := ReadJSON(filepath.Join(t.TempDir(), "missing"), &got); !os.IsNotExist(err) {
		t.Errorf("missing file error = %v", err)
	}
}

func TestLocks(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	r1, err := RLock("store")
	if err != nil {
		t.Fatal(err)
	}
	r2, err := RLock("store")
	if err != nil {
		t.Fatal(err)
	}

	got := make(chan struct{})
	go func() {
		unlock, _ := Lock("store")
		close(got)
		unlock()
	}()
	select {
	case <-got:
		t.Fatal("exclusive lock taken while shared locks are held")
	case <-time.After(100 * time.Millisecond):
	}
	r1()
	r2()
	select {
	case <-got:
	case <-time.After(2 * time.Second):
		t.Fatal("exclusive lock never acquired")
	}
}
