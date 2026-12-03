// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package container

import "testing"

func TestHealthTransitions(t *testing.T) {
	h := Health{Status: Starting}
	fail, pass := HealthResult{ExitCode: 1}, HealthResult{}
	h.Record(fail, 2, true)
	h.Record(fail, 2, true)
	if h.Status != Starting || h.FailingStreak != 0 {
		t.Fatalf("failures in the start period counted: %+v", h)
	}
	h.Record(pass, 2, true)
	if h.Status != Healthy {
		t.Fatalf("passing check: %s", h.Status)
	}
	h.Record(fail, 2, true)
	if h.Status != Healthy || h.FailingStreak != 1 {
		t.Fatalf("one failure after healthy: %+v", h)
	}
	h.Record(fail, 2, false)
	if h.Status != Unhealthy {
		t.Fatalf("retries reached: %s", h.Status)
	}
	for range 10 {
		h.Record(pass, 2, false)
	}
	if h.Status != Healthy || h.FailingStreak != 0 || len(h.Log) != 5 {
		t.Fatalf("recovered: %s streak %d log %d", h.Status, h.FailingStreak, len(h.Log))
	}
}

func TestRefreshKeepsTheExitCodeTheShimSaved(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	c, err := New("race", Config{Image: "x"})
	if err != nil {
		t.Fatal(err)
	}
	SaveState(c.ID, State{Status: Exited, ExitCode: 137})
	c.State = State{Status: Running, ShimPid: 1 << 22}
	refresh(c)
	if c.State.ExitCode != 137 || c.State.Error != "" {
		t.Fatalf("refresh replaced the saved exit with %d %q", c.State.ExitCode, c.State.Error)
	}
}
