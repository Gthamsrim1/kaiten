// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"errors"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/image"
)

type healthFlags struct {
	cmd                            *string
	interval, timeout, startPeriod *time.Duration
	retries                        *int
	disable                        *bool
}

func newHealthFlags(c *command) *healthFlags {
	return &healthFlags{
		cmd:         c.string("health-cmd", "", "command to run to check health"),
		interval:    c.Duration("health-interval", 0, "time between health checks (default 30s)"),
		timeout:     c.Duration("health-timeout", 0, "maximum time one check may take (default 30s)"),
		startPeriod: c.Duration("health-start-period", 0, "failures in this period after start do not count"),
		retries:     c.int("health-retries", 0, "consecutive failures that make the container unhealthy (default 3)"),
		disable:     c.bool("no-healthcheck", "disable the image's health check"),
	}
}

func (h *healthFlags) apply(from *image.Healthcheck) (*image.Healthcheck, error) {
	if *h.disable {
		if *h.cmd != "" {
			return nil, errors.New("--no-healthcheck and --health-cmd cannot be combined")
		}
		return nil, nil
	}
	var out image.Healthcheck
	if from != nil {
		out = *from
	}
	if *h.cmd != "" {
		out.Test = []string{"CMD-SHELL", *h.cmd}
	}
	if len(out.Test) == 0 || out.Test[0] == "NONE" {
		return nil, nil
	}
	for _, d := range []*time.Duration{h.interval, h.timeout, h.startPeriod} {
		if *d < 0 {
			return nil, errors.New("health check durations cannot be negative")
		}
	}
	if *h.retries < 0 {
		return nil, errors.New("--health-retries cannot be negative")
	}
	if *h.interval > 0 {
		out.Interval = *h.interval
	}
	if *h.timeout > 0 {
		out.Timeout = *h.timeout
	}
	if *h.startPeriod > 0 {
		out.StartPeriod = *h.startPeriod
	}
	if *h.retries > 0 {
		out.Retries = *h.retries
	}
	return &out, nil
}

func healthWord(status string) string {
	if status == "starting" {
		return "health: starting"
	}
	return status
}

func healthOf(c *container.Container) string {
	if c.State.Health == nil {
		return "none"
	}
	return c.State.Health.Status
}
