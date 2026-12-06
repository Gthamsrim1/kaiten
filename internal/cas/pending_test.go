// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cas

import (
	"crypto/sha256"
	"sync"
	"testing"
)

func TestFlushWhileOtherWritersQueue(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Go(func() {
			for i := range 200 {
				data := []byte{byte(w), byte(i), byte(i >> 8), 1, 2, 3}
				s.PutAsync(sha256.Sum256(data), data)
				if i%10 == 0 {
					if err := s.Flush(); err != nil {
						t.Error(err)
					}
				}
			}
		})
	}
	wg.Wait()
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	for w := range 4 {
		for i := range 200 {
			if !s.Has(sha256.Sum256([]byte{byte(w), byte(i), byte(i >> 8), 1, 2, 3})) {
				t.Fatalf("chunk %d/%d missing after flush", w, i)
			}
		}
	}
}
