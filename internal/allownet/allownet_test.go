// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package allownet

import (
	"net/netip"
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	got, err := Parse([]string{"GitHub.com", "db.example.com:5432", "github.com:22", "github.com:443"})
	want := []string{"github.com:80", "github.com:443", "db.example.com:5432", "github.com:22"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v %v", got, err)
	}
	if h := Hosts(got); len(h) != 2 || h[0].IP != "127.77.0.1" || len(h[0].Ports) != 3 || h[1].IP != "127.77.0.2" {
		t.Errorf("hosts %+v", h)
	}
	for _, bad := range []string{"", "*.example.com", "1.2.3.4", "1.2.3.4:80", "::1", "localhost", "a b", "a\n1.1.1.1 b", "x:0", "x:70000", "x:", "https://x.com"} {
		if got, err := Parse([]string{bad}); err == nil {
			t.Errorf("%q accepted: %v", bad, got)
		}
	}
}

func TestPublic(t *testing.T) {
	for _, ip := range []string{"140.82.112.3", "2606:4700::1111", "64:ff9b::8c52:7003"} {
		if !public(netip.MustParseAddr(ip)) {
			t.Errorf("%s refused", ip)
		}
	}
	for _, ip := range []string{"127.0.0.1", "10.0.0.1", "192.168.1.1", "172.16.0.1", "169.254.169.254", "100.100.100.200", "0.0.0.0", "::", "::1",
		"::ffff:127.0.0.1", "fd00::1", "fe80::1", "64:ff9b::7f00:1", "64:ff9b::a00:1", "224.0.0.1", "255.255.255.255"} {
		if public(netip.MustParseAddr(ip)) {
			t.Errorf("%s allowed", ip)
		}
	}
}
