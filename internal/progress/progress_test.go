// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package progress

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestPlainBuild(t *testing.T) {
	var out bytes.Buffer
	b := New(&out, Build, "build app:1")
	r := b.Add("[1/3] RUN make", "")
	r.Start("")
	r.Log("compiling\r\n")
	r.Log("progress 10%\rprogress 100%")
	r.Finish(Done, "")
	c := b.Add("[2/3] COPY a b", "")
	c.Start("")
	c.Finish(Cached, "")
	f := b.Add("[3/3] RUN false", "")
	f.Start("")
	f.Finish(Failed, "exit code: 1")
	b.Done(false, "build failed at [3/3] RUN false", "   ╭─ last output")
	b.Stop()

	got := out.String()
	for _, want := range []string{
		"⟳ build app:1\n",
		"▸ [1/3] RUN make\n  │ compiling\n  │ progress 100%\n  ● done in ",
		"▸ [2/3] COPY a b\n  ◍ reused\n",
		"▸ [3/3] RUN false\n  ✕ exit code: 1\n",
		"✕ build failed at [3/3] RUN false\n   ╭─ last output\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if tail := r.Tail(); len(tail) != 2 || tail[1] != "progress 100%" {
		t.Errorf("carriage-return progress kept: %q", tail)
	}
	if n, cached := b.Counts(); n != 3 || cached != 1 {
		t.Errorf("counts %d/%d", n, cached)
	}
	if strings.Contains(got, "\x1b[") {
		t.Error("plain output contains escape codes")
	}
}

func TestPlainBuildConcurrent(t *testing.T) {
	var out bytes.Buffer
	b := New(&out, Build, "")
	deps := b.Add("[deps 7/7] RUN pnpm install", "")
	deps.Start("")
	app := b.Add("[app 2/9] RUN apk add tini", "")
	app.Start("")
	deps.Log("resolved 672")
	app.Finish(Done, "")
	deps.Log("added 672")
	deps.Finish(Done, "")
	for _, want := range []string{
		"  │ [deps 7/7] resolved 672\n",
		"  ● [app 2/9] done in ",
		"  │ added 672\n",
		"\n  ● done in ",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
	if tag("plain name") != "plain name" {
		t.Error("tag of a name without brackets")
	}
}

func TestPlainPull(t *testing.T) {
	var out bytes.Buffer
	v := NewPullView(&out, "pull nginx:alpine")
	l := v.Layer("a2318d6c47ec", 2_000_000)
	l.Waiting()
	l.Downloading(1_000_000, 2_000_000)
	l.Downloading(2_000_000, 2_000_000)
	l.Done()
	v.Layer("b1b2b3b4b5b6", 5).Exists()
	if v.Fetched() != 2_000_000 {
		t.Errorf("fetched %d", v.Fetched())
	}
	v.Done(true, "nginx:alpine · 2 layers", "   digest sha256:abc")
	v.Stop()
	want := "⟳ pull nginx:alpine\n● a2318d6c47ec  2.0 MB fetched\n◍ b1b2b3b4b5b6  already here\n● nginx:alpine · 2 layers\n   digest sha256:abc\n"
	if out.String() != want {
		t.Errorf("pull output:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestPlainCompose(t *testing.T) {
	var out bytes.Buffer
	b := New(&out, Compose, "up shop")
	c := b.Add("db", "")
	c.Info("127.0.0.1:5433 → 5432")
	c.Start("creating")
	c.Status("created")
	c.Status("created")
	c.Finish(Done, "ready")
	l := NestedPull(b).Layer("aaaa", 10)
	l.Downloading(5, 10)
	l.Done()
	b.Stop()
	want := "⟳ up shop\n◐ db  creating  127.0.0.1:5433 → 5432\n◐ db  created  127.0.0.1:5433 → 5432\n● db  ready  127.0.0.1:5433 → 5432\n  ◐ aaaa  fetching\n  ● aaaa  fetched\n"
	if out.String() != want {
		t.Errorf("compose output:\n%q\nwant\n%q", out.String(), want)
	}
}

func TestFrames(t *testing.T) {
	b := &Board{style: Build, start: time.Now(), title: "build x", result: Running, frame: 5}
	r := &Row{b: b, id: 1, name: "[deps 3/6] RUN pnpm install", state: Running, start: time.Now(), tail: []string{"resolved 812"}}
	b.rows = []*Row{r, {b: b, id: 2, name: "[deps 2/6] WORKDIR /app", state: Cached}}
	lines := frame(b, 100)
	if !strings.Contains(lines[0], "kaiten") || !strings.Contains(lines[0], "build x") {
		t.Errorf("header %q", lines[0])
	}
	if !strings.Contains(lines[1], "1/2") || !strings.Contains(lines[1], "◍") {
		t.Errorf("belt %q", lines[1])
	}
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"RUN pnpm install", "┊ resolved 812", "reused"} {
		if !strings.Contains(joined, want) {
			t.Errorf("build frame lacks %q:\n%s", want, joined)
		}
	}

	b.Done(true, "built x", "   image abc")
	final := strings.Join(frame(b, 100), "\n")
	if !strings.Contains(final, "built x") || !strings.Contains(final, "image abc") || strings.Contains(final, "1/2") {
		t.Errorf("final frame:\n%s", final)
	}

	p := &Board{style: Pull, result: Running}
	p.rows = []*Row{{b: p, name: "a2318d6c47ec", status: "fetching", state: Running, cur: 50, total: 100}}
	if l := pullRows(p)[0]; !strings.Contains(l, "████████████") || !strings.Contains(l, "50 B / 100 B") {
		t.Errorf("pull row %q", l)
	}
}

func TestBeltMoves(t *testing.T) {
	b := &Board{style: Compose}
	b.rows = []*Row{{b: b, state: Done}, {b: b, state: Running}, {b: b, state: Pending}}
	a := belt(b, 80)
	b.frame += 2
	if belt(b, 80) == a {
		t.Error("belt did not move between frames")
	}
	if visible(a) > 80 {
		t.Errorf("belt wider than the terminal: %d", visible(a))
	}
}

func TestFitHumanSeconds(t *testing.T) {
	if got := fit("\x1b[32mhello world\x1b[0m", 5); visible(got) > 5 {
		t.Errorf("fit kept %d visible chars: %q", visible(got), got)
	}
	if fit("short", 80) != "short" {
		t.Error("fit changed a short line")
	}
	for n, want := range map[int64]string{999: "999 B", 12_300_000: "12.3 MB", 2_500_000_000: "2.50 GB"} {
		if Human(n) != want {
			t.Errorf("Human(%d) = %s", n, Human(n))
		}
	}
	if Seconds(1500*time.Millisecond) != "1.5s" || Seconds(125*time.Second) != "2m05s" {
		t.Error("Seconds formatting")
	}
	if m := meter(100, 100); !strings.Contains(m, strings.Repeat("█", 24)) {
		t.Errorf("full meter %q", m)
	}
}

func TestClamp(t *testing.T) {
	lines := make([]string, 50)
	for i := range lines {
		lines[i] = fmt.Sprint(i)
	}
	got := clamp(lines, 20, true)
	if len(got) != 19 || got[0] != "0" || got[2] != "2" || got[3] != "34" || got[18] != "49" {
		t.Errorf("clamp kept %v", got)
	}
	for _, h := range []int{0, 3, 6} {
		if len(clamp(lines, h, true)) != 50 {
			t.Errorf("tiny height %d trimmed", h)
		}
	}
	if len(clamp(lines, 20, false)) != 50 {
		t.Error("final frame trimmed")
	}
}

func TestHeldWritesNothingUntilShown(t *testing.T) {
	var out bytes.Buffer
	b := Held(&out, Compose, "pull images for app")
	r := b.Add("db", "")
	r.Start("pulling")
	r.Finish(Done, "pulled")
	b.Printf("note\n")
	if out.Len() != 0 {
		t.Fatalf("held board wrote %q", out.String())
	}
	b.Show()
	b.Done(true, "pulled 1 image")
	b.Stop()
	got := out.String()
	if !strings.HasPrefix(got, "⟳ pull images for app\n") || !strings.Contains(got, "note\n") || !strings.Contains(got, "pulled 1 image") {
		t.Fatalf("unexpected output after Show:\n%s", got)
	}
}

func TestPlainTagsLineAfterAnotherRow(t *testing.T) {
	var out bytes.Buffer
	b := New(&out, Build, "")
	broken := b.Add("[broken 2/2] RUN exit 3", "")
	broken.Start("")
	slow := b.Add("[slow 2/2] RUN sleep 60", "")
	slow.Start("")
	broken.Finish(Failed, "exited with code 3")
	slow.Finish(Failed, "cancelled")
	if !strings.Contains(out.String(), "  ✕ [slow 2/2] cancelled\n") {
		t.Errorf("cancel line not attributed:\n%s", out.String())
	}
}
