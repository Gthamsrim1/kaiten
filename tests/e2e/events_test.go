// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"strings"
	"testing"
	"time"
)

func TestEvents(t *testing.T) {
	setup(t)
	since := time.Now().Format(time.RFC3339Nano)
	ok(t, "run", "--name", "ev1", "-l", "team=a", image, "sh", "-c", "exit 0")
	ok(t, "rename", "ev1", "ev2")
	ok(t, "rm", "ev2")
	ok(t, "undo")
	ok(t, "rm", "ev2")
	k(t, "", "run", "--rm", "--name", "ev3", image, "sh", "-c", "exit 3")
	ok(t, "volume", "create", "evv")
	ok(t, "volume", "rm", "evv")
	ok(t, "network", "create", "evn")
	ok(t, "network", "rm", "evn")
	show := func(args ...string) string {
		return ok(t, append([]string{"events", "--since", since, "--until", "0s"}, args...)...)
	}
	list := func(format string, args ...string) string {
		return strings.Join(strings.Fields(show(append(args, "--format", format)...)), " ")
	}
	if got := list("{{.Action}}", "--filter", "label=team=a"); got != "create start die rename destroy restore destroy" {
		t.Errorf("container events: %q", got)
	}
	if got := list("{{.Action}}{{.Actor.Attributes.exitCode}}", "-f", "container=ev3", "-f", "event=die", "-f", "event=destroy"); got != "die3<no value> destroy<no value>" && got != "die3 destroy<no value>" && got != "die3 destroy" {
		t.Errorf("--rm container: %q", got)
	}
	if got := list("{{.Type}}:{{.Action}}", "-f", "type=volume", "-f", "type=network"); got != "volume:create volume:destroy network:create network:destroy" {
		t.Errorf("volume and network events: %q", got)
	}
	if out := show("-f", "event=rename"); !strings.Contains(out, "container rename ") || !strings.Contains(out, "oldName=ev1") {
		t.Errorf("default format: %q", out)
	}
}
