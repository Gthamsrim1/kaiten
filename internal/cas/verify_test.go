// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cas

import (
	"crypto/rand"
	"errors"
	"os"
	"testing"
)

func TestDamagedChunkIsReported(t *testing.T) {
	random := make([]byte, 64<<10)
	rand.Read(random)
	damage := map[string]func(p string){
		"empty":     func(p string) { os.WriteFile(p, nil, 0o644) },
		"truncated": func(p string) { os.Truncate(p, 1000) },
		"bit flip": func(p string) {
			b, _ := os.ReadFile(p)
			b[len(b)/2] ^= 1
			os.WriteFile(p, b, 0o644)
		},
	}
	for name, fn := range damage {
		t.Run(name, func(t *testing.T) {
			s, _ := Open(t.TempDir())
			h, err := s.Put(random)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Verify(h); err != nil {
				t.Fatalf("healthy chunk: %v", err)
			}
			fn(s.path(h))
			if err := s.Verify(h); !errors.Is(err, ErrCorrupt) {
				t.Fatalf("Verify = %v, want ErrCorrupt", err)
			}
			if name == "bit flip" {
				return
			}
			if _, err := s.Get(h, uint32(len(random))); !errors.Is(err, ErrCorrupt) {
				t.Fatalf("Get = %v, want ErrCorrupt", err)
			}
		})
	}
}

func TestCompressedBitFlipFailsRead(t *testing.T) {
	s, _ := Open(t.TempDir())
	data := make([]byte, 64<<10)
	for i := range data {
		data[i] = byte(i % 7)
	}
	h, _ := s.Put(data)
	b, _ := os.ReadFile(s.path(h))
	b[len(b)-6] ^= 0xff
	os.WriteFile(s.path(h), b, 0o644)
	if _, err := s.Get(h, uint32(len(data))); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("Get = %v, want ErrCorrupt", err)
	}
}
