// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pgp

import (
	"bytes"
	"os"
	"testing"
)

func load(t *testing.T) (sums, sig []byte) {
	t.Helper()
	sums, err := os.ReadFile("testdata/SHA256SUMS")
	if err != nil {
		t.Fatal(err)
	}
	if sig, err = os.ReadFile("testdata/SHA256SUMS.asc"); err != nil {
		t.Fatal(err)
	}
	return sums, sig
}

func TestVerifyRelease(t *testing.T) {
	sums, sig := load(t)
	if err := Verify(ReleaseKey, sums, sig); err != nil {
		t.Fatalf("genuine release rejected: %v", err)
	}
}

func TestVerifyRejectsTamperedChecksums(t *testing.T) {
	sums, sig := load(t)
	evil := bytes.Replace(sums, []byte("kaiten-linux-amd64"), []byte("kaiten-linux-amd65"), 1)
	if bytes.Equal(evil, sums) {
		evil = append(append([]byte(nil), sums...), '\n')
	}
	if err := Verify(ReleaseKey, evil, sig); err == nil {
		t.Fatal("tampered SHA256SUMS accepted")
	}
	if err := Verify(ReleaseKey, append(sums, ' '), sig); err == nil {
		t.Fatal("extended SHA256SUMS accepted")
	}
}

func TestVerifyRejectsForgedSignature(t *testing.T) {
	sums, sig := load(t)
	raw, err := dearmor(sig)
	if err != nil {
		t.Fatal(err)
	}
	forged := append([]byte(nil), raw...)
	forged[len(forged)-10] ^= 0xff
	if err := Verify(ReleaseKey, sums, forged); err == nil {
		t.Fatal("forged signature accepted")
	}
	if err := Verify(ReleaseKey, sums, nil); err == nil {
		t.Fatal("missing signature accepted")
	}
}

func TestVerifyRejectsOtherKey(t *testing.T) {
	sums, sig := load(t)
	raw, err := dearmor(ReleaseKey)
	if err != nil {
		t.Fatal(err)
	}
	other := append([]byte(nil), raw...)
	other[40] ^= 0x01
	if err := Verify(other, sums, sig); err == nil {
		t.Fatal("signature accepted for a different key")
	}
}

func TestEmbeddedKeyMatchesPackaging(t *testing.T) {
	published, err := os.ReadFile("../../packaging/kaiten-release.asc")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(published, ReleaseKey) {
		t.Fatal("internal/pgp/release-key.asc differs from packaging/kaiten-release.asc")
	}
}
