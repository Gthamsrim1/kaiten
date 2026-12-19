// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package home

import (
	"os"
	"path/filepath"
	"sync"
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

func TestWriteFileConcurrent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "image.json")
	var wg sync.WaitGroup
	errs := make(chan error, 32)
	for i := range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- WriteJSON(path, map[string]int{"n": i % 2})
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	var got map[string]int
	if err := ReadJSON(path, &got); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("temp files left behind: %v", entries)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o644 {
		t.Errorf("mode %v", info.Mode())
	}
	if err := WriteFile(filepath.Join(dir, "missing", "x"), nil, 0o644); err == nil {
		t.Error("wrote into a missing directory")
	}
}

func TestProtect(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data")
	t.Setenv("KAITEN_ROOT", root)
	for _, prepare := range []func(){func() {}, func() { os.Chmod(root, 0o755) }} {
		prepare()
		Protect()
		if info, err := os.Stat(root); err != nil || info.Mode().Perm() != 0o700 {
			t.Fatalf("data root: %v %v", info, err)
		}
	}
}
