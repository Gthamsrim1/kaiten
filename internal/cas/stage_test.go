// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cas

import (
	"bytes"
	"crypto/sha256"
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
