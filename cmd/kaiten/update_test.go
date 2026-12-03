// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"
)

func TestHasSum(t *testing.T) {
	list := []byte("aaa  kaiten-linux-amd64\nbbb *kaiten-linux-arm64\nccc  kaiten_0.4.0_amd64.deb\n")
	for _, c := range []struct {
		name, sum string
		want      bool
	}{
		{"kaiten-linux-amd64", "aaa", true},
		{"kaiten-linux-arm64", "bbb", true},
		{"kaiten-linux-amd64", "bbb", false},
		{"kaiten-linux", "aaa", false},
	} {
		if got := hasSum(list, c.name, c.sum); got != c.want {
			t.Errorf("hasSum(%s, %s) = %v", c.name, c.sum, got)
		}
	}
}

func TestVerifyReleaseRefusesUnsignedOrTampered(t *testing.T) {
	sums, err := os.ReadFile("../../internal/pgp/testdata/SHA256SUMS")
	if err != nil {
		t.Fatal(err)
	}
	sig, _ := os.ReadFile("../../internal/pgp/testdata/SHA256SUMS.asc")
	bin := []byte("a malicious kaiten binary")
	if err := verifyRelease(bin, sums, sig, "kaiten-linux-amd64"); err == nil {
		t.Fatal("a binary that is not in the signed SHA256SUMS was accepted")
	}
	sum := sha256.Sum256(bin)
	forged := append([]byte(hex.EncodeToString(sum[:])+"  kaiten-linux-amd64\n"), sums...)
	if err := verifyRelease(bin, forged, sig, "kaiten-linux-amd64"); err == nil {
		t.Fatal("a SHA256SUMS edited to list a malicious binary was accepted")
	}
	if err := verifyRelease(bin, forged, nil, "kaiten-linux-amd64"); err == nil {
		t.Fatal("an unsigned SHA256SUMS was accepted")
	}
}
