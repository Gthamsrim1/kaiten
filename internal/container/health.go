// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package container

import (
	"os"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/home"
)

const (
	Starting  = "starting"
	Healthy   = "healthy"
	Unhealthy = "unhealthy"
)

type HealthResult struct {
	Start    time.Time
	End      time.Time
	ExitCode int
	Output   string
}

type Health struct {
	Status        string
	FailingStreak int
	Log           []HealthResult
}

func SaveHealth(id string, h Health) error { return home.WriteJSON(Dir(id, "health.json"), h) }

func ClearHealth(id string) { os.Remove(Dir(id, "health.json")) }

func (h *Health) Record(r HealthResult, retries int, starting bool) {
	h.Log = append(h.Log, r)
	if len(h.Log) > 5 {
		h.Log = h.Log[len(h.Log)-5:]
	}
	if r.ExitCode == 0 {
		h.Status, h.FailingStreak = Healthy, 0
		return
	}
	if starting && h.Status == Starting {
		return
	}
	h.FailingStreak++
	if h.FailingStreak >= retries {
		h.Status = Unhealthy
	}
}
