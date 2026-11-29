// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package chunk

import (
	"bytes"
	"crypto/rand"
	"testing"
)

func BenchmarkStream16MB(b *testing.B) {
	data := make([]byte, 16<<20)
	rand.Read(data)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := Stream(bytes.NewReader(data), Default, func(Chunk) error { return nil }); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBuzhashRoll(b *testing.B) {
	h := NewBuzhash(Default.Window)
	b.SetBytes(1)
	for i := 0; i < b.N; i++ {
		h.Roll(byte(i))
	}
}
