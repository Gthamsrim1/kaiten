// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package network

import (
	"net/netip"
	"os"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/container"
)

func TestLeasesAndHosts(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	var ids []string
	for _, name := range []string{"a", "b"} {
		c, err := container.New(name, container.Config{Pod: Pod})
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(container.Dir(c.ID, "hosts"), []byte("127.0.0.1\tlocalhost\n"), 0o644)
		ids = append(ids, c.ID)
	}
	for _, name := range []string{"front", "back"} {
		if _, err := Create(name, nil); err != nil {
			t.Fatal(err)
		}
		for _, id := range ids {
			if _, err := Lease(name, id); err != nil {
				t.Fatal(err)
			}
		}
		SyncHosts(name)
	}
	hosts := func(id string) string {
		data, _ := os.ReadFile(container.Dir(id, "hosts"))
		return string(data)
	}
	const base, front, back = "127.0.0.1\tlocalhost\n", "# kaiten network front\n", "# kaiten network back\n"
	a, b := "10.90.0.2\ta\n10.90.0.3\tb\n", "10.90.1.2\ta\n10.90.1.3\tb\n"
	SyncHosts("front")
	if got, want := hosts(ids[0]), base+back+b+front+a; got != want {
		t.Errorf("a sync of one network changed another:\n%s", got)
	}
	if c := Holder(netip.MustParseAddr("10.90.1.3")); c == nil || c.ID != ids[1] {
		t.Errorf("holder %v", c)
	}
	if err := Release("front", ids[1]); err != nil {
		t.Fatal(err)
	}
	SyncHosts("front")
	if got := hosts(ids[1]); got != base+back+b {
		t.Errorf("b still lists front:\n%s", got)
	}
	if got := hosts(ids[0]); got != base+back+b+front+"10.90.0.2\ta\n" {
		t.Errorf("a still lists b:\n%s", got)
	}
	if ip, _ := Lease("front", ids[1]); ip != "10.90.0.3" {
		t.Errorf("the address was not freed: %s", ip)
	}
}
