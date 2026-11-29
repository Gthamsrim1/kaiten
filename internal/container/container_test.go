// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package container

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestNewLoadFind(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	a, err := New("web", Config{Image: "nginx"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := New("", Config{Image: "alpine", Hostname: "box"})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.ID) != 64 || a.Config.Hostname != a.ShortID() || b.Config.Hostname != "box" {
		t.Errorf("ids/hostnames: %s %s %s", a.ID, a.Config.Hostname, b.Config.Hostname)
	}
	if !strings.Contains(b.Name, "_") {
		t.Errorf("generated name %q", b.Name)
	}
	if _, err := New("web", Config{}); err == nil {
		t.Error("duplicate name accepted")
	}
	for _, d := range []string{"upper", "work", "lower", "rootfs"} {
		if _, err := os.Stat(Dir(a.ID, d)); err != nil {
			t.Errorf("%s not created", d)
		}
	}

	for _, q := range []string{"web", a.ID, a.ID[:5]} {
		if c, err := Find(q); err != nil || c.ID != a.ID {
			t.Errorf("Find(%q) = %v", q, err)
		}
	}
	if _, err := Find("nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
	list, _ := List()
	if len(list) != 2 || list[0].ID != b.ID {
		t.Errorf("list should be newest first: %d", len(list))
	}
	if c, _ := Load(a.ID); c.State.Status != Created || c.Config.Image != "nginx" {
		t.Errorf("loaded %+v", c)
	}
}

func TestAmbiguousPrefix(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	for i := 0; i < 40; i++ {
		New("", Config{})
	}
	list, _ := List()
	seen := map[byte]bool{}
	for _, c := range list {
		if seen[c.ID[0]] {
			if _, err := Find(c.ID[:1]); err == nil || !strings.Contains(err.Error(), "ambiguous") {
				t.Errorf("ambiguous prefix %q: %v", c.ID[:1], err)
			}
			return
		}
		seen[c.ID[0]] = true
	}
}

func TestStaleRunningStateIsExited(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	c, _ := New("", Config{})
	SaveState(c.ID, State{Status: Running, ShimPid: 999999999})
	got, _ := Load(c.ID)
	if got.State.Status != Exited || got.State.ExitCode != 255 || got.State.FinishedAt.IsZero() {
		t.Errorf("dead shim left state %+v", got.State)
	}
	if Alive(os.Getpid(), "no-such-id-in-cmdline") {
		t.Error("Alive matched an unrelated process")
	}
}

func TestRandomName(t *testing.T) {
	taken := map[string]bool{}
	for i := 0; i < len(adjectives)*len(nouns)+50; i++ {
		n := randomName(taken)
		if taken[n] {
			t.Fatalf("duplicate name %s", n)
		}
		taken[n] = true
	}
}
