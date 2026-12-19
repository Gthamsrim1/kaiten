// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/events"
)

func cmdEvents(args []string) {
	cmd := newCommand("events", "[OPTIONS]")
	since := cmd.string("since", "", "also show events since a time (RFC 3339) or a duration ago (e.g. 10m)")
	until := cmd.string("until", "", "stop at a time (RFC 3339) or a duration ago")
	format := cmd.string("format", "", "Go template or 'json'")
	filterList := cmd.list("f,filter", "filter: type, event, container, image, volume, network, label")
	if rest := cmd.parse(args); len(rest) > 0 {
		fatalf("events takes no arguments, got %q", rest[0])
	}
	f := parseFilters(*filterList)
	f.check("type", "event", "container", "image", "volume", "network", "label")
	if *format == "json" {
		*format = "{{json .}}"
	}
	if strings.HasPrefix(*format, "table") {
		fatalf("--format table does not work for events")
	}
	from, err := parseTime(*since)
	if err != nil {
		fatal(err)
	}
	to, err := parseTime(*until)
	if err != nil {
		fatal(err)
	}
	err = events.Read(from, to, func(e events.Event) error {
		switch {
		case !eventMatch(e, f):
		case *format != "":
			printFormatted(*format, []any{e}, nil)
		default:
			var attrs []string
			for k, v := range e.Actor.Attributes {
				attrs = append(attrs, k+"="+v)
			}
			slices.Sort(attrs)
			fmt.Fprintf(os.Stdout, "%s %s %s %s (%s)\n", time.Unix(0, e.TimeNano).Format("2006-01-02T15:04:05.000000000Z07:00"),
				e.Type, e.Action, e.Actor.ID, strings.Join(attrs, ", "))
		}
		return nil
	})
	if err != nil {
		fatal(err)
	}
}

func eventMatch(e events.Event, f filters) bool {
	attrs := e.Actor.Attributes
	for _, kind := range []string{"container", "image", "volume", "network"} {
		if !f.any(kind, func(v string) bool {
			if e.Type != kind {
				return kind != "volume" && attrs[kind] == v
			}
			return attrs["name"] == v || e.Actor.ID == v || len(v) >= 4 && strings.HasPrefix(strings.TrimPrefix(e.Actor.ID, "sha256:"), v)
		}) {
			return false
		}
	}
	return f.any("type", func(v string) bool { return e.Type == v }) &&
		f.any("event", func(v string) bool { return e.Action == v || strings.HasPrefix(e.Action, v+":") }) &&
		f.any("label", func(v string) bool { return labelMatch(attrs, v) })
}
