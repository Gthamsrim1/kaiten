// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cas

import (
	"bytes"
	"crypto/rand"
	"testing"
)

func chunks(n int, random bool) [][]byte {
	out := make([][]byte, n)
	for i := range out {
		out[i] = make([]byte, 64<<10)
		if random {
			rand.Read(out[i])
		} else {
			copy(out[i], bytes.Repeat([]byte{byte(i), 'k', 'a', 'i'}, 16<<10))
		}
	}
	return out
}

func benchPut(b *testing.B, random bool) {
	s, _ := Open(b.TempDir())
	data := chunks(b.N, random)
	b.SetBytes(64 << 10)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := s.Put(data[i]); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPutCompressible(b *testing.B) { benchPut(b, false) }
func BenchmarkPutRandom(b *testing.B)       { benchPut(b, true) }

func BenchmarkPutDuplicate(b *testing.B) {
	s, _ := Open(b.TempDir())
	data := chunks(1, true)[0]
	s.Put(data)
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.Put(data)
	}
}

func benchRead(b *testing.B, cached bool) {
	s, _ := Open(b.TempDir())
	data := chunks(64, false)
	hashes := make([][32]byte, len(data))
	for i, d := range data {
		hashes[i], _ = s.Put(d)
	}
	if !cached {
		s.cache = newLRU(0)
	}
	dst := make([]byte, 64<<10)
	b.SetBytes(64 << 10)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := s.ReadAt(hashes[i%len(hashes)], 64<<10, 0, dst); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkReadAtCached(b *testing.B)   { benchRead(b, true) }
func BenchmarkReadAtFromDisk(b *testing.B) { benchRead(b, false) }
