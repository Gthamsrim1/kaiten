// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package logfile

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func collect(t *testing.T, path string, o Options) []Entry {
	t.Helper()
	var out []Entry
	if err := Read(path, o, func(e Entry) error {
		e.Line = append([]byte(nil), e.Line...)
		out = append(out, e)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

func lines(es []Entry) string {
	var b strings.Builder
	for _, e := range es {
		b.WriteString(e.Stream[:3] + ":" + string(e.Line))
		if !e.Partial {
			b.WriteString("|")
		}
	}
	return b.String()
}

func TestWriterFramesStreams(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.log")
	w, err := Open(path, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	w.Stream("stdout").Write([]byte("one\ntwo\npart"))
	w.Stream("stderr").Write([]byte("err\n"))
	w.Event("started")
	w.Close()
	all := collect(t, path, Options{Tail: -1})
	if got := lines(all); got != "std:one|std:two|std:partstd:err|" {
		t.Errorf("got %q", got)
	}
	if all[0].Time.IsZero() || all[3].Stream != "stderr" {
		t.Errorf("entries %+v", all)
	}
	if got := lines(collect(t, path, Options{Tail: -1, Events: true})); !strings.HasSuffix(got, "eve:started|") {
		t.Errorf("events: %q", got)
	}
}

func TestRotationAndTail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.log")
	w, _ := Open(path, 200, 3)
	for i := range 40 {
		fmt.Fprintf(w.Stream("stdout"), "line %02d\n", i)
	}
	w.Close()
	files := Files(path)
	if len(files) != 3 {
		t.Fatalf("kept %d files: %v", len(files), files)
	}
	for _, f := range files {
		if st, _ := os.Stat(f); st.Size() > 200 {
			t.Errorf("%s is %d bytes", f, st.Size())
		}
	}
	tail := collect(t, path, Options{Tail: 5})
	if got := lines(tail); got != "std:line 35|std:line 36|std:line 37|std:line 38|std:line 39|" {
		t.Errorf("tail 5 = %q", got)
	}
	all := collect(t, path, Options{Tail: -1})
	if len(all) == 0 || len(all) >= 40 || string(all[len(all)-1].Line) != "line 39" {
		t.Errorf("rotation kept %d lines", len(all))
	}
	if got := collect(t, path, Options{Tail: 1000}); len(got) != len(all) {
		t.Errorf("tail beyond start: %d vs %d", len(got), len(all))
	}
}

func TestSinceAndLegacy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.log")
	os.WriteFile(path, []byte("plain old line\n2020-01-01T00:00:00Z stdout F old\n2030-01-01T00:00:00Z stdout F new\n"), 0o644)
	got := lines(collect(t, path, Options{Tail: -1, Since: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)}))
	if got != "std:plain old line|std:new|" {
		t.Errorf("since: %q", got)
	}
}

func TestFollowSeesNewLinesAndRotation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.log")
	w, _ := Open(path, 300, 2)
	var done atomic.Bool
	got := make(chan string, 100)
	go func() {
		Read(path, Options{Tail: -1, Follow: true, Done: done.Load}, func(e Entry) error {
			got <- string(e.Line)
			return nil
		})
		close(got)
	}()
	for i := range 30 {
		fmt.Fprintf(w.Stream("stdout"), "msg %02d\n", i)
		time.Sleep(2 * time.Millisecond)
	}
	deadline := time.After(5 * time.Second)
	seen := map[string]bool{}
	for len(seen) < 30 {
		select {
		case l := <-got:
			seen[l] = true
		case <-deadline:
			t.Fatalf("follow saw %d of 30 lines", len(seen))
		}
	}
	done.Store(true)
	for range got {
	}
}

func TestOneLargeWriteStaysWithinTheLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.log")
	w, _ := Open(path, 4096, 2)
	var b strings.Builder
	for i := range 400 {
		fmt.Fprintf(&b, "line%d\n", i)
	}
	w.Stream("stdout").Write([]byte(b.String()))
	w.Close()
	files := Files(path)
	if len(files) != 2 {
		t.Fatalf("kept %d files: %v", len(files), files)
	}
	for _, f := range files {
		if st, _ := os.Stat(f); st.Size() > 4096 {
			t.Errorf("%s is %d bytes, limit 4096", f, st.Size())
		}
	}
	all := collect(t, path, Options{Tail: -1})
	if len(all) == 0 || string(all[len(all)-1].Line) != "line399" || all[0].Partial {
		t.Errorf("lines after rotation: %d, last %q", len(all), all[len(all)-1].Line)
	}
	for _, e := range all {
		if !strings.HasPrefix(string(e.Line), "line") {
			t.Fatalf("split inside a line: %q", e.Line)
		}
	}
}
