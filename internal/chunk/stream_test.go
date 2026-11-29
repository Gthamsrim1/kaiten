// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package chunk

import (
	"bytes"
	"errors"
	"math/rand"
	"testing"
	"testing/iotest"
)

func TestStreamMatchesSplit(t *testing.T) {
	for _, size := range []int{0, 1, 1000, 300 * 1024, 3 * 1024 * 1024, 11*1024*1024 + 7} {
		data := make([]byte, size)
		rand.New(rand.NewSource(int64(size))).Read(data)

		want, err := Split(data, Default)
		if err != nil {
			t.Fatal(err)
		}

		var got []Chunk
		total, err := Stream(bytes.NewReader(data), Default, func(c Chunk) error {
			c.Data = append([]byte(nil), c.Data...)
			got = append(got, c)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}

		if total != int64(size) {
			t.Fatalf("size %d: total = %d", size, total)
		}
		if len(got) != len(want) {
			t.Fatalf("size %d: %d chunks, want %d", size, len(got), len(want))
		}
		for i := range want {
			if got[i].Hash != want[i].Hash || got[i].Offset != want[i].Offset {
				t.Fatalf("size %d: chunk %d differs", size, i)
			}
		}
	}
}

func TestStreamShortReads(t *testing.T) {
	data := make([]byte, 600*1024)
	rand.New(rand.NewSource(7)).Read(data)
	want, _ := Split(data, Default)

	var got []Chunk
	_, err := Stream(iotest.OneByteReader(bytes.NewReader(data)), Default, func(c Chunk) error {
		got = append(got, Chunk{Hash: c.Hash, Offset: c.Offset})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("%d chunks, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Hash != want[i].Hash {
			t.Fatalf("chunk %d differs", i)
		}
	}
}

func TestStreamErrors(t *testing.T) {
	boom := errors.New("boom")
	if _, err := Stream(iotest.ErrReader(boom), Default, func(Chunk) error { return nil }); !errors.Is(err, boom) {
		t.Errorf("read error = %v", err)
	}
	data := make([]byte, 1<<20)
	if _, err := Stream(bytes.NewReader(data), Default, func(Chunk) error { return boom }); !errors.Is(err, boom) {
		t.Errorf("callback error = %v", err)
	}
	if _, err := Stream(bytes.NewReader(data), Params{}, func(Chunk) error { return nil }); err == nil {
		t.Error("invalid params accepted")
	}
}
