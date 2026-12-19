// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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

func TestOlder(t *testing.T) {
	for _, c := range []struct {
		tag, than string
		want      bool
	}{{"v0.6.9", "0.7.0", true}, {"v0.7.0", "0.7.0", false}, {"v0.10.0", "0.9.9", false}, {"v1.0.0", "0.7.0", false}, {"v0.7.0", "0.7.1", true}} {
		if got := older(c.tag, c.than); got != c.want {
			t.Errorf("older(%s, %s) = %v", c.tag, c.than, got)
		}
	}
}

func TestReplaceBinaryChecksTheVersion(t *testing.T) {
	dir := t.TempDir()
	self := filepath.Join(dir, "kaiten")
	write(t, self, "old")
	release := []byte("#!/bin/sh\necho kaiten 0.8.0\n")
	if err := replaceBinary(self, release, "v0.9.0"); err == nil || !strings.Contains(err.Error(), "0.8.0") {
		t.Errorf("installed a 0.8.0 binary published as v0.9.0: %v", err)
	}
	if b, _ := os.ReadFile(self); string(b) != "old" {
		t.Errorf("rejected update replaced the binary: %q", b)
	}
	if err := replaceBinary(self, release, "v0.8.0"); err != nil {
		t.Error(err)
	}
	if b, _ := os.ReadFile(self); string(b) != string(release) {
		t.Errorf("update not installed: %q", b)
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Errorf("temporary downloads left behind: %v", left)
	}
}

func TestDownloadIsBounded(t *testing.T) {
	defer func(n int) { maxDownload = n }(maxDownload)
	maxDownload = 8
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, r.URL.Path[1:]) }))
	defer srv.Close()
	if b, err := download(srv.URL + "/12345678"); err != nil || string(b) != "12345678" {
		t.Errorf("download at the limit: %q %v", b, err)
	}
	if _, err := download(srv.URL + "/123456789"); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Errorf("download over the limit: %v", err)
	}
}
