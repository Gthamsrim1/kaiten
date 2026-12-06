// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layer

import (
	"bytes"
	"errors"
	"io"
	"math/rand/v2"
	"testing"
	"testing/iotest"
	"time"
)

func TestReadAheadPassesEveryByte(t *testing.T) {
	data := make([]byte, 5*aheadBlock+123)
	r := rand.New(rand.NewPCG(1, 2))
	for i := range data {
		data[i] = byte(r.Uint32())
	}
	a := ReadAhead(iotest.HalfReader(bytes.NewReader(data)))
	got, err := io.ReadAll(iotest.OneByteReader(io.LimitReader(a, 7)))
	if err != nil || !bytes.Equal(got, data[:7]) {
		t.Fatalf("first bytes: %v", err)
	}
	rest, err := io.ReadAll(a)
	if err != nil || !bytes.Equal(rest, data[7:]) {
		t.Fatalf("rest differs (%d bytes, err %v)", len(rest), err)
	}
	a.Close()
}

func TestReadAheadCloseEarlyDoesNotHang(t *testing.T) {
	a := ReadAhead(bytes.NewReader(make([]byte, 64*aheadBlock)))
	io.ReadFull(a, make([]byte, 10))
	done := make(chan struct{})
	go func() { a.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Close blocked")
	}
	if _, err := a.Read(make([]byte, 1)); err == nil {
		t.Fatal("read after close succeeded")
	}
}

func TestReadAheadReportsReadErrors(t *testing.T) {
	boom := errors.New("boom")
	a := ReadAhead(io.MultiReader(bytes.NewReader([]byte("abc")), iotest.ErrReader(boom)))
	got, err := io.ReadAll(a)
	if string(got) != "abc" || !errors.Is(err, boom) {
		t.Fatalf("got %q, %v", got, err)
	}
	a.Close()
}
