// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/image"
)

var psHeaders = map[string]string{"ID": "CONTAINER ID", "Image": "IMAGE", "Command": "COMMAND", "CreatedAt": "CREATED AT",
	"RunningFor": "CREATED", "Ports": "PORTS", "State": "STATE", "Status": "STATUS", "Names": "NAMES",
	"Labels": "LABELS", "Mounts": "MOUNTS", "Networks": "NETWORKS", "Size": "SIZE"}

type psRow struct {
	c      *container.Container
	ID     string
	Image  string
	Names  string
	State  string
	Status string
}

func newPsRow(c *container.Container, image string, noTrunc bool) psRow {
	id := c.ShortID()
	if noTrunc {
		id = c.ID
	}
	return psRow{c: c, ID: id, Image: image, Names: c.Name, State: string(c.State.Status), Status: dockerStatus(c)}
}

func (r psRow) Command() string {
	cmd := strings.Join(r.c.Config.Cmd, " ")
	if len(cmd) > 20 {
		cmd = cmd[:19] + "…"
	}
	return strconv.Quote(cmd)
}

func (r psRow) CreatedAt() string { return r.c.Created.Format("2006-01-02 15:04:05 -0700 MST") }

func (r psRow) RunningFor() string { return humanDuration(time.Since(r.c.Created)) + " ago" }

func (r psRow) Ports() string {
	var out []string
	for _, p := range r.c.Config.Ports {
		host := p.HostIP
		if host == "" {
			host = "0.0.0.0"
		}
		proto := p.Proto
		if proto == "" {
			proto = "tcp"
		}
		out = append(out, fmt.Sprintf("%s:%d->%d/%s", host, p.HostPort, p.ContainerPort, proto))
	}
	return strings.Join(out, ", ")
}

func (r psRow) Labels() string {
	var out []string
	for k, v := range r.c.Config.Labels {
		out = append(out, k+"="+v)
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

func (r psRow) Label(name string) string { return r.c.Config.Labels[name] }

func (r psRow) Mounts() string {
	var out []string
	for _, m := range r.c.Config.Mounts {
		if m.Type == "volume" {
			out = append(out, m.Source)
		} else if m.Type == "bind" {
			out = append(out, m.Source)
		}
	}
	return strings.Join(out, ",")
}

func (r psRow) Networks() string {
	if r.c.Config.Pod != "" {
		return r.c.Config.Pod
	}
	return r.c.Config.Network
}

func (r psRow) Size() string { return "0B" }

func dockerStatus(c *container.Container) string {
	s := c.State
	switch s.Status {
	case container.Running:
		if s.Health != nil {
			return "Up " + humanDuration(time.Since(s.StartedAt)) + " (" + healthWord(s.Health.Status) + ")"
		}
		return "Up " + humanDuration(time.Since(s.StartedAt))
	case container.Paused:
		return "Up " + humanDuration(time.Since(s.StartedAt)) + " (Paused)"
	case container.Restarting:
		return fmt.Sprintf("Restarting (%d) %s ago", s.ExitCode, humanDuration(time.Since(s.FinishedAt)))
	case container.Exited:
		return fmt.Sprintf("Exited (%d) %s ago", s.ExitCode, humanDuration(time.Since(s.FinishedAt)))
	}
	return "Created"
}

func humanDuration(d time.Duration) string {
	unit := func(n int, one string) string {
		if n == 1 {
			return "1 " + one
		}
		return strconv.Itoa(n) + " " + one + "s"
	}
	switch {
	case d < time.Second:
		return "Less than a second"
	case d < time.Minute:
		return unit(int(d.Seconds()), "second")
	case d < time.Hour:
		return unit(int(d.Minutes()), "minute")
	case d < 48*time.Hour:
		return unit(int(d.Hours()), "hour")
	case d < 30*24*time.Hour:
		return unit(int(d.Hours()/24), "day")
	}
	return unit(int(d.Hours()/24/30), "month")
}

type tagIndex map[string][]string

func loadTagIndex() tagIndex {
	tags, _ := image.Tags()
	idx := tagIndex{}
	for name, id := range tags {
		idx[id] = append(idx[id], name)
	}
	for id := range idx {
		sort.Strings(idx[id])
	}
	return idx
}
