// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"testing"
)

func TestUnitQuote(t *testing.T) {
	if got := unitQuote(`A=b c%d"e\f`); got != `"A=b c%%d\"e\\f"` {
		t.Errorf("unitQuote: %s", got)
	}
}

func TestDefaultRoute(t *testing.T) {
	dir := t.TempDir()
	v4, v6 := dir+"/route", dir+"/ipv6_route"
	write(t, v4, "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\tMTU\tWindow\tIRTT\neth0\t0001A8C0\t00000000\t0001\t0\t0\t0\t00FFFFFF\t0\t0\t0\n")
	z := "00000000000000000000000000000000"
	write(t, v6, z+" 00 "+z+" 00 "+z+" ffffffff 00000001 00000000 00200200 lo\n")
	if hasDefaultRoute(v4, 1, 7, "00000000") || hasDefaultRoute(v6, 0, 1, z) {
		t.Error("found a default route where there is none")
	}
	write(t, v4, "eth0\t00000000\t0101A8C0\t0003\t0\t0\t100\t00000000\t0\t0\t0\n")
	write(t, v6, z+" 00 "+z+" 00 fe800000000000000000000000000001 00000064 00000000 00000000 00000003 eth0\n")
	if !hasDefaultRoute(v4, 1, 7, "00000000") || !hasDefaultRoute(v6, 0, 1, z) {
		t.Error("missed a default route")
	}
}

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}
