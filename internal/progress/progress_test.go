// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package progress

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestPlainBuild(t *testing.T) {
	var out bytes.Buffer
	b := New(&out, Build, "")
	r := b.Add("[1/2] RUN make", "")
	r.Start("")
	r.Log("compiling\r\n")
	r.Log("progress 10%\rprogress 100%")
	r.Finish(Done, "")
	b.Add("[2/2] COPY a b", "").Finish(Cached, "")
	f := b.Add("[3/3] RUN false", "")
	f.Start("")
	f.Finish(Failed, `process "/bin/sh -c false" did not complete successfully: exit code: 1`)
	e := b.Add("exporting to image", "")
	e.Start("")
	b.Sub("naming to docker.io/library/x:1", "").Finish(Done, "")
	e.Finish(Done, "")
	b.Stop()

	got := out.String()
	for _, want := range []string{
		"#1 [1/2] RUN make\n", "#1 0.", " compiling\n", " progress 100%\n", "#1 DONE ",
		"#2 [2/2] COPY a b\n#2 CACHED\n",
		"#3 ERROR: process \"/bin/sh -c false\" did not complete successfully: exit code: 1\n",
		"#4 exporting to image\n#4 naming to docker.io/library/x:1 done\n#4 DONE",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if tail := f.Tail(); len(tail) != 0 {
		t.Errorf("tail of a silent step: %q", tail)
	}
	if tail := r.Tail(); len(tail) != 2 || tail[1] != "progress 100%" {
		t.Errorf("carriage-return progress kept: %q", tail)
	}
}

func TestPlainPullAndCompose(t *testing.T) {
	var out bytes.Buffer
	v := NewPullView(&out)
	l := v.Layer("a2318d6c47ec", 100)
	l.Waiting()
	l.Downloading(10, 100)
	l.Downloading(90, 100)
	l.Done()
	v.Layer("b1b2b3b4b5b6", 1).Exists()
	v.Stop()
	want := "a2318d6c47ec: Pulling fs layer\na2318d6c47ec: Waiting\na2318d6c47ec: Downloading\na2318d6c47ec: Pull complete\nb1b2b3b4b5b6: Pulling fs layer\nb1b2b3b4b5b6: Already exists\n"
	if out.String() != want {
		t.Errorf("pull output:\n%s\nwant:\n%s", out.String(), want)
	}

	out.Reset()
	b := New(&out, Compose, "Running")
	c := b.Add("Container shop-db", "")
	c.Start("Creating")
	c.Status("Created")
	c.Status("Created")
	c.Finish(Done, "Healthy")
	b.Stop()
	if out.String() != " Container shop-db  Creating\n Container shop-db  Created\n Container shop-db  Healthy\n" {
		t.Errorf("compose output:\n%q", out.String())
	}
}

func TestFrames(t *testing.T) {
	b := &Board{style: Build, start: time.Now()}
	r := &Row{b: b, id: 1, name: "[deps 3/6] RUN pnpm install", state: Running, start: time.Now(), tail: []string{"resolved 812"}}
	b.rows = []*Row{r, {b: b, id: 2, name: "[deps 2/6] WORKDIR /app", state: Cached}}
	lines := buildFrame(b)
	if !strings.Contains(lines[0], "[+] Building") || !strings.Contains(lines[0], "(1/2)") {
		t.Errorf("header %q", lines[0])
	}
	if !strings.Contains(lines[1], " => [deps 3/6] RUN pnpm install") || !strings.Contains(lines[2], "=> => # resolved 812") || !strings.Contains(lines[3], "CACHED [deps 2/6]") {
		t.Errorf("build frame %q", lines)
	}

	p := &Board{style: Pull}
	p.rows = []*Row{{b: p, name: "a2318d6c47ec", status: "Downloading", state: Running, cur: 50, total: 100}}
	if l := pullFrame(p)[0]; !strings.Contains(l, "a2318d6c47ec: Downloading [=========================>") || !strings.Contains(l, "50B/100B") {
		t.Errorf("pull frame %q", l)
	}

	c := &Board{style: Compose, title: "Running", frame: 3}
	c.rows = []*Row{{b: c, name: "Container x", status: "Started", state: Done}, {b: c, name: "Container y", status: "Starting", state: Running, start: time.Now()}}
	lines = composeFrame(c)
	if !strings.Contains(lines[0], "[+] Running 1/2") || !strings.Contains(lines[1], "✔") || !strings.Contains(lines[2], spinner[3]) {
		t.Errorf("compose frame %q", lines)
	}
}

func TestFitAndHuman(t *testing.T) {
	if got := fit("\x1b[32mhello world\x1b[0m", 5); visible(got) > 5 || !strings.HasPrefix(got, "\x1b[32m") {
		t.Errorf("fit kept %d visible chars: %q", visible(got), got)
	}
	if fit("short", 80) != "short" {
		t.Error("fit changed a short line")
	}
	for n, want := range map[int64]string{999: "999B", 12_300_000: "12.30MB", 2_500_000_000: "2.50GB"} {
		if human(n) != want {
			t.Errorf("human(%d) = %s", n, human(n))
		}
	}
	if bar(100, 100) != "["+strings.Repeat("=", 50)+"]" {
		t.Error("full bar")
	}
}
