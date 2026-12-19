// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package shim

import (
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

type capped struct {
	b strings.Builder
}

func (c *capped) Write(p []byte) (int, error) {
	if room := 4096 - c.b.Len(); room > 0 {
		c.b.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func HealthCommand(test []string) []string {
	if len(test) == 0 {
		return nil
	}
	switch test[0] {
	case "CMD":
		return test[1:]
	case "CMD-SHELL":
		return []string{"/bin/sh", "-c", strings.Join(test[1:], " ")}
	case "NONE":
		return nil
	}
	return []string{"/bin/sh", "-c", strings.Join(test, " ")}
}

func orDefault(d, def time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return def
}

func monitorHealth(c container.Container, exited <-chan struct{}) {
	container.ClearHealth(c.ID)
	hc := c.Config.Healthcheck
	if hc == nil {
		return
	}
	cmd := HealthCommand(hc.Test)
	if len(cmd) == 0 {
		return
	}
	interval, timeout := orDefault(hc.Interval, 30*time.Second), orDefault(hc.Timeout, 30*time.Second)
	retries := hc.Retries
	if retries <= 0 {
		retries = 3
	}
	h := container.Health{Status: container.Starting}
	container.SaveHealth(c.ID, h)
	start := time.Now()
	for {
		select {
		case <-exited:
			return
		case <-time.After(interval):
		}
		before := h.Status
		h.Record(probe(&c, cmd, timeout), retries, time.Since(start) < hc.StartPeriod)
		select {
		case <-exited:
			return
		default:
			container.SaveHealth(c.ID, h)
			if h.Status != before {
				c.Event("health_status: " + string(h.Status))
			}
		}
	}
}

func probe(c *container.Container, cmd []string, timeout time.Duration) container.HealthResult {
	var out capped
	r := container.HealthResult{Start: time.Now()}
	code, err := runtime.Exec(c, runtime.ExecOptions{Cmd: cmd, Timeout: timeout, Output: &out})
	if err != nil {
		out.Write([]byte(err.Error()))
		if code == 0 {
			code = -1
		}
	}
	r.End, r.ExitCode, r.Output = time.Now(), code, out.b.String()
	return r
}
