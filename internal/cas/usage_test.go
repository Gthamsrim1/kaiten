// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cas

import (
	"bytes"
	"testing"
)

func walkSize(t *testing.T, s *Store) int64 {
	t.Helper()
	var total int64
	s.Walk(func(_ [32]byte, size int64) error { total += size; return nil })
	return total
}

func TestUsageTracksPutsAndRemoves(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if n, err := s.Usage(); err != nil || n != 0 {
		t.Fatalf("empty store usage %d %v", n, err)
	}
	var hashes [][32]byte
	for i := range 20 {
		h, err := s.Put(bytes.Repeat([]byte{byte(i)}, 1000+i*37))
		if err != nil {
			t.Fatal(err)
		}
		hashes = append(hashes, h)
	}
	s.Put(bytes.Repeat([]byte{0}, 1000))
	if got, want := must(s.Usage()), walkSize(t, s); got != want {
		t.Errorf("after puts usage %d, files %d", got, want)
	}
	for _, h := range hashes[:7] {
		s.Remove(h)
	}
	if got, want := must(s.Usage()), walkSize(t, s); got != want {
		t.Errorf("after removes usage %d, files %d", got, want)
	}
	n, freed := s.Prune(map[[32]byte]int64{hashes[10]: 0, hashes[11]: 0})
	if n != 2 || freed != 0 {
		t.Errorf("prune removed %d", n)
	}
	sizes := map[[32]byte]int64{}
	s.Walk(func(h [32]byte, size int64) error { sizes[h] = size; return nil })
	delete(sizes, hashes[12])
	s.Prune(sizes)
	if got, want := must(s.Usage()), walkSize(t, s); got <= want {
		t.Errorf("after prune usage %d, files %d", got, want)
	}
	if got, err := s.recount(); err != nil || got != walkSize(t, s) {
		t.Errorf("recount %d", got)
	}
}

func must(n int64, err error) int64 {
	if err != nil {
		panic(err)
	}
	return n
}
