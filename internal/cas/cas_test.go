// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cas

import (
	"bytes"
	"crypto/sha256"
	"math/rand"
	"os"
	"sync"
	"testing"
	"time"
)

func blob(seed, n int) []byte {
	b := make([]byte, n)
	rand.New(rand.NewSource(int64(seed))).Read(b[:n/2])
	return b
}

func TestPutAsyncFlush(t *testing.T) {
	s, _ := Open(t.TempDir())
	var hashes [][32]byte
	var data [][]byte
	buf := make([]byte, 64<<10)
	for i := 0; i < 50; i++ {
		d := blob(i, 64<<10)
		copy(buf, d)
		h := sha256.Sum256(d)
		s.PutAsync(h, buf)
		hashes, data = append(hashes, h), append(data, d)
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	for i, h := range hashes {
		got, err := s.Get(h, uint32(len(data[i])))
		if err != nil || !bytes.Equal(got, data[i]) {
			t.Fatalf("chunk %d: %v", i, err)
		}
	}
}

func TestPutAsyncReportsErrors(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	os.Chmod(dir, 0o500)
	defer os.Chmod(dir, 0o755)
	if os.Getuid() == 0 {
		t.Skip("root ignores permissions")
	}
	d := blob(1, 1000)
	s.PutAsync(sha256.Sum256(d), d)
	if err := s.Flush(); err == nil {
		t.Error("write into a read-only store reported no error")
	}
}

func TestConcurrentReadersShareOneLoad(t *testing.T) {
	s, _ := Open(t.TempDir())
	d := blob(3, 200<<10)
	h, _ := s.Put(d)
	s.cache = newLRU(1 << 20)

	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(off int64) {
			defer wg.Done()
			dst := make([]byte, 1000)
			n, err := s.ReadAt(h, uint32(len(d)), off, dst)
			if err != nil || !bytes.Equal(dst[:n], d[off:off+int64(n)]) {
				t.Errorf("read at %d: %v", off, err)
			}
		}(int64(i * 1000))
	}
	wg.Wait()
	if loads := s.loads.Load(); loads != 1 {
		t.Errorf("chunk decoded %d times, want 1", loads)
	}
}

func TestReadAtPastEnd(t *testing.T) {
	s, _ := Open(t.TempDir())
	h, _ := s.Put([]byte("abc"))
	if n, err := s.ReadAt(h, 3, 10, make([]byte, 4)); n != 0 || err != nil {
		t.Errorf("read past end = %d, %v", n, err)
	}
	if _, err := s.ReadAt([32]byte{1}, 3, 0, make([]byte, 4)); err == nil {
		t.Error("missing chunk read without error")
	}
}

func TestEvictionKeepsHeldBuffers(t *testing.T) {
	c := newLRU(64 << 10)
	held := newBuf(64 << 10)
	held.data = append(held.data, bytes.Repeat([]byte{7}, 64<<10)...)
	c.put([32]byte{1}, held)
	ref, _ := c.get([32]byte{1})
	for i := 2; i < 20; i++ {
		b := newBuf(64 << 10)
		b.data = append(b.data, bytes.Repeat([]byte{byte(i)}, 64<<10)...)
		c.put([32]byte{byte(i)}, b)
		b.release()
	}
	if c.has([32]byte{1}) {
		t.Fatal("entry not evicted")
	}
	for _, v := range ref.data {
		if v != 7 {
			t.Fatal("held buffer was reused while referenced")
		}
	}
	ref.release()
	held.release()
	if c.size > c.limit {
		t.Errorf("cache over limit: %d > %d", c.size, c.limit)
	}
}

func TestBufferClasses(t *testing.T) {
	for size, want := range map[int]int{1: 32 << 10, 40 << 10: 64 << 10, 256 << 10: 256 << 10, 300 << 10: 300 << 10} {
		if b := newBuf(size); cap(b.data) != want {
			t.Errorf("size %d: capacity %d, want %d", size, cap(b.data), want)
		}
	}
}

func TestPrefetchAndTrim(t *testing.T) {
	s, _ := Open(t.TempDir())
	d := blob(9, 100<<10)
	h, _ := s.Put(d)
	s.Prefetch(h, uint32(len(d)))
	deadline := time.Now().Add(2 * time.Second)
	for !s.cache.has(h) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !s.cache.has(h) {
		t.Fatal("prefetch did not cache the chunk")
	}

	released := make(chan struct{}, 1)
	go s.TrimWhenIdle(20*time.Millisecond, func() { released <- struct{}{} })
	select {
	case <-released:
	case <-time.After(2 * time.Second):
		t.Fatal("idle store was never trimmed")
	}
	if s.cache.has(h) {
		t.Error("cache not emptied when idle")
	}
}

func TestWalkRemoveSync(t *testing.T) {
	s, _ := Open(t.TempDir())
	a, _ := s.Put([]byte("a"))
	b, _ := s.Put([]byte("b"))
	if err := s.Sync(); err != nil {
		t.Fatal(err)
	}
	seen := map[[32]byte]bool{}
	s.Walk(func(h [32]byte, size int64) error { seen[h] = size > 0; return nil })
	if !seen[a] || !seen[b] || len(seen) != 2 {
		t.Fatalf("walk saw %v", seen)
	}
	if err := s.Remove(a); err != nil || s.Has(a) {
		t.Errorf("remove: %v", err)
	}
	if err := s.Remove(a); err != nil {
		t.Errorf("removing twice: %v", err)
	}
}

func TestCodec(t *testing.T) {
	text := bytes.Repeat([]byte("kaiten "), 500)
	if enc := Compress(text); enc[0] != encZstd || len(enc) >= len(text) {
		t.Errorf("compressible data stored as %d bytes, encoding %d", len(enc), enc[0])
	}
	random := blob(5, 4096)
	rand.New(rand.NewSource(5)).Read(random)
	if enc := Compress(random); enc[0] != encRaw || len(enc) != len(random)+1 {
		t.Errorf("incompressible data: encoding %d, %d bytes", enc[0], len(enc))
	}
	for _, d := range [][]byte{text, random} {
		if got, err := Decompress(Compress(d)); err != nil || !bytes.Equal(got, d) {
			t.Errorf("round trip: %v", err)
		}
	}
	for _, bad := range [][]byte{nil, {9, 1, 2}, {encZstd, 1, 2, 3}} {
		if _, err := Decompress(bad); err == nil {
			t.Errorf("corrupt object %v decoded", bad)
		}
	}
}
