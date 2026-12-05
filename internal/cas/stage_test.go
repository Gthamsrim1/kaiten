// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cas

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"
)

func TestPutAsyncPublishesOnlyOnFlush(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	data := bytes.Repeat([]byte("chunk"), 1000)
	h := sha256.Sum256(data)
	s.PutAsync(h, data)
	s.PutAsync(h, data)
	s.wg.Wait()
	if s.Has(h) {
		t.Fatal("chunk visible under its name before Flush synced it")
	}
	if tmps, _ := filepath.Glob(filepath.Join(s.dir, "*", ".tmp-*")); len(tmps) != 1 {
		t.Fatalf("want one staged write for a repeated chunk, got %d", len(tmps))
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(h, uint32(len(data)))
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("chunk after Flush: %v", err)
	}
	if tmps, _ := filepath.Glob(filepath.Join(s.dir, "*", ".tmp-*")); len(tmps) != 0 {
		t.Fatalf("staged files left after Flush: %v", tmps)
	}
}

func TestSameChunkFromTwoStoresIsCountedOnce(t *testing.T) {
	dir := t.TempDir()
	a, _ := Open(dir)
	b, _ := Open(dir)
	if n, err := a.Usage(); err != nil || n != 0 {
		t.Fatalf("empty store usage %d, %v", n, err)
	}
	data := bytes.Repeat([]byte("shared"), 1000)
	h := sha256.Sum256(data)
	a.PutAsync(h, data)
	b.PutAsync(h, data)
	a.wg.Wait()
	b.wg.Wait()
	if err := a.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := b.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := b.PutHashed(h, data); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(a.path(h))
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := a.Usage(); n != info.Size() {
		t.Fatalf("usage %d after writing one %d-byte chunk from two stores", n, info.Size())
	}
	if tmps, _ := filepath.Glob(filepath.Join(dir, "*", ".tmp-*")); len(tmps) != 0 {
		t.Fatalf("staged files left: %v", tmps)
	}
}
