// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/project"
)

func TestOnceSharesWork(t *testing.T) {
	b := &Builder{abort: make(chan struct{})}
	var calls atomic.Int32
	want := &image.Image{ID: "x"}
	var wg sync.WaitGroup
	var shared atomic.Int32
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			img, cached, err := b.once("run:k", func() (*image.Image, bool, error) {
				calls.Add(1)
				time.Sleep(50 * time.Millisecond)
				return want, false, nil
			})
			if err != nil || img != want {
				t.Errorf("got %v %v", img, err)
			}
			if cached {
				shared.Add(1)
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 1 || shared.Load() != 7 {
		t.Errorf("ran %d times, %d waiters reported reuse", calls.Load(), shared.Load())
	}
}

func TestOnceFailureCancels(t *testing.T) {
	b := &Builder{abort: make(chan struct{})}
	boom := errors.New("boom")
	if _, _, err := b.once("stage:a", func() (*image.Image, bool, error) { return nil, false, boom }); err != boom {
		t.Fatal(err)
	}
	select {
	case <-b.abort:
	default:
		t.Fatal("failure did not cancel the build")
	}
	if !b.cancelled() {
		t.Error("cancelled() false after failure")
	}
	if _, _, err := b.once("stage:a", nil); err != boom {
		t.Errorf("waiter got %v", err)
	}
	b.cancel()
}

func TestCycles(t *testing.T) {
	b := &Builder{Recipes: map[string]*project.Recipe{
		"a": {From: "b"},
		"b": {From: "alpine", Steps: []project.Step{{Copy: "--from=c /x /x"}}},
		"c": {From: "a"},
		"d": {From: "alpine", Steps: []project.Step{{Copy: "--from=e /x /x"}, {Copy: "--from=nginx:alpine /y /y"}}},
		"e": {From: "alpine"},
	}}
	if err := b.checkCycles("a"); err == nil || !strings.Contains(err.Error(), "loop") {
		t.Errorf("cycle not found: %v", err)
	}
	if err := b.checkCycles("d"); err != nil {
		t.Errorf("false cycle: %v", err)
	}
	if got := b.deps(b.Recipes["d"]); len(got) != 1 || got[0] != "e" {
		t.Errorf("deps %v", got)
	}
}
