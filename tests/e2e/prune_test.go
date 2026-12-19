// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func ownRoot(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	root := filepath.Join(dir, "root")
	t.Setenv("KAITEN_ROOT", root)
	setup(t)
	t.Cleanup(func() {
		if ids := strings.Fields(k(t, "", "ps", "-aq").out); len(ids) > 0 {
			k(t, "", append([]string{"rm", "-f"}, ids...)...)
		}
		k(t, "", "volume", "prune", "-a", "-f")
		k(t, "", "undo", "--empty", "-f")
	})
	return root
}

func TestPruneNeverRemovesUnasked(t *testing.T) {
	ownRoot(t)
	ok(t, "run", "--name", "idle", "--network", "none", "-v", "named:/x", image, "true")
	ok(t, "volume", "create", "loose")
	ok(t, "network", "create", "lonely")
	ok(t, "tag", image, "other:1")

	intact := func(after string) {
		t.Helper()
		if !strings.Contains(ok(t, "ps", "-a"), "idle") || !strings.Contains(ok(t, "volume", "ls", "-q"), "loose") ||
			!strings.Contains(ok(t, "network", "ls"), "lonely") || !strings.Contains(ok(t, "images"), "other:1") {
			t.Fatalf("%s removed something", after)
		}
	}
	for _, prune := range [][]string{{"system", "prune"}, {"system", "prune", "-a"}, {"container", "prune"}, {"volume", "prune", "-a"}, {"network", "prune"}} {
		for _, tail := range []struct {
			args  []string
			stdin string
			code  int
		}{{[]string{"--help"}, "y\n", 0}, {[]string{"--dry-run"}, "y\n", 0}, {[]string{"--dry-run", "-f"}, "y\n", 0},
			{[]string{"--nope"}, "y\n", 2}, {[]string{"extra"}, "y\n", 1}, {nil, "", 1}, {nil, "n\n", 1}, {nil, "\n", 1}} {
			args := append(append([]string{}, prune...), tail.args...)
			r := k(t, tail.stdin, args...)
			if r.code != tail.code {
				t.Errorf("kaiten %v with input %q exited %d, want %d: %s%s", args, tail.stdin, r.code, tail.code, r.out, r.err)
			}
			intact(strings.Join(args, " "))
		}
	}

	out := ok(t, "system", "prune", "--dry-run")
	if !strings.Contains(out, "idle") || strings.Contains(out, "other:1") || !strings.Contains(out, "frees about") {
		t.Errorf("dry run: %s", out)
	}
	if out := ok(t, "system", "prune", "-a", "--dry-run"); !strings.Contains(out, "other:1") {
		t.Errorf("dry run with -a does not list the unused image: %s", out)
	}
	if r := k(t, "y\n", "system", "prune"); r.code != 0 || !strings.Contains(r.out, "removed container idle") {
		t.Errorf("confirmed prune: %d %s%s", r.code, r.out, r.err)
	}
	ok(t, "volume", "prune", "-f")
	ok(t, "network", "prune", "-f")
	if ls := ok(t, "volume", "ls", "-q") + ok(t, "network", "ls", "-q"); strings.TrimSpace(ls) != "" {
		t.Errorf("left after a forced prune: %q", ls)
	}
	if !strings.Contains(ok(t, "images"), "other:1") {
		t.Error("prune without -a removed a tagged image")
	}
}

func TestDiskUsageIsComplete(t *testing.T) {
	root := ownRoot(t)
	fill := "dd if=/dev/urandom of=/data/blob bs=1M count=8 2>/dev/null; dd if=/dev/urandom of=/own bs=1M count=3 2>/dev/null; echo logged"
	if multiUID() {
		fill += "; chown -R 70:70 /data; chmod 700 /data"
	}
	ok(t, "run", "--name", "writer", "--network", "none", "-v", "db:/data", image, "sh", "-c", fill)
	os.MkdirAll(filepath.Join(root, "lazy", "files"), 0o755)
	os.WriteFile(filepath.Join(root, "lazy", "files", "abandoned"), make([]byte, 2<<20), 0o644)

	df := ok(t, "system", "df", "-v")
	line := func(pattern string) string {
		m := regexp.MustCompile(`(?m)^\s*` + pattern + `.*$`).FindString(df)
		if m == "" {
			t.Fatalf("no line matching %q:\n%s", pattern, df)
		}
		return m
	}
	for pattern, want := range map[string]string{`volumes\s`: "8.4 MB", `db\s`: "8.4 MB", `containers\s`: "3.1 MB", `writer\s`: "3.1 MB", `leftovers\s`: "2.1 MB"} {
		if got := line(pattern); !strings.Contains(got, want) {
			t.Errorf("want %s in %q", want, got)
		}
	}
	if !strings.Contains(line(`db\s`), "writer") {
		t.Errorf("df does not show who uses the volume: %s", line(`db\s`))
	}

	m := regexp.MustCompile(`total\s+([\d.]+) MB`).FindStringSubmatch(df)
	if m == nil {
		t.Fatalf("no total:\n%s", df)
	}
	total, _ := strconv.ParseFloat(m[1], 64)
	find := []string{"find", root, "-type", "f", "-printf", "%s\n"}
	if multiUID() {
		find = append([]string{"unshare", "--user", "--map-root-user", "--map-auto"}, find...)
	}
	out, err := exec.Command(find[0], find[1:]...).Output()
	if err != nil {
		t.Skipf("cannot measure the data folder: %v", err)
	}
	real := 0.0
	for _, size := range strings.Fields(string(out)) {
		n, _ := strconv.ParseFloat(size, 64)
		real += n
	}
	if real /= 1e6; total < real*0.98-0.1 || total > real*1.02+0.1 {
		t.Errorf("df total is %.1f MB, the data folder holds %.1f MB", total, real)
	}

	for _, args := range [][]string{{"images", "df"}, {"image", "df"}} {
		if out := ok(t, args...); !strings.Contains(out, image) || !strings.Contains(out, "writer") || !strings.Contains(out, "only here") {
			t.Errorf("%v: %s", args, out)
		}
	}
}
