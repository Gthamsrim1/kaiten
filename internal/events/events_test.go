// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package events

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestRecordAndRead(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	start := time.Now()
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Go(func() {
			Record("container", "start", fmt.Sprint(i), With(map[string]string{"team": "a", "name": "spoof"}, Named("web\nx", "image", "alpine")))
		})
	}
	wg.Wait()
	seen := map[string]bool{}
	err := Read(start, time.Now(), func(e Event) error {
		a := e.Actor.Attributes
		if e.Type != "container" || e.Action != "start" || a["name"] != "web\nx" || a["image"] != "alpine" || a["team"] != "a" || e.TimeNano < start.UnixNano() {
			t.Errorf("event %+v", e)
		}
		seen[e.Actor.ID] = true
		return nil
	})
	if err != nil || len(seen) != 50 {
		t.Errorf("read %d events, %v", len(seen), err)
	}

	got, stop := make(chan Event, 10), errors.New("stop")
	go Read(time.Time{}, time.Time{}, func(e Event) error { got <- e; return stop })
	deadline := time.After(10 * time.Second)
	for n := 0; ; n++ {
		Record("volume", "create", "v", Named("v"))
		select {
		case e := <-got:
			if e.Type != "volume" {
				t.Errorf("without since, got an old event %+v", e)
			}
			return
		case <-deadline:
			t.Fatal("a new event did not arrive")
		case <-time.After(50 * time.Millisecond):
		}
	}
}
