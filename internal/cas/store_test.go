// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cas

import (
	"bytes"
	"crypto/rand"
	"testing"
)

func TestPutGetRoundTrip(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	random := make([]byte, 4096)
	rand.Read(random)

	for _, data := range [][]byte{bytes.Repeat([]byte("kaiten"), 1000), random, {}} {
		h, err := s.Put(data)
		if err != nil {
			t.Fatal(err)
		}
		s.cache = newLRU(0)
		got, err := s.Get(h, uint32(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, data) {
			t.Fatalf("round trip mismatch for %d bytes", len(data))
		}
	}
}

func TestPutDeduplicatesAndCompresses(t *testing.T) {
	s, _ := Open(t.TempDir())
	data := bytes.Repeat([]byte("a"), 64*1024)

	h1, _ := s.Put(data)
	h2, _ := s.Put(data)
	if h1 != h2 {
		t.Fatal("same content produced different hashes")
	}

	count, total := 0, int64(0)
	s.Walk(func(_ [32]byte, size int64) error { count++; total += size; return nil })
	if count != 1 {
		t.Fatalf("stored %d objects, want 1", count)
	}
	if total >= int64(len(data))/10 {
		t.Fatalf("compressible chunk stored as %d bytes", total)
	}
}
