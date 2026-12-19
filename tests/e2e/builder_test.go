// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuilderPrune(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "kaiten.yml"), []byte(`name: bprune
images:
  app:
    from: `+image+`
    steps:
      - run: echo built > /built
        cache: /var/cache/bprune
`), 0o644)
	for range 2 {
		if r := inDir(t, dir, "build"); r.code != 0 {
			t.Fatalf("build: %s", r.err)
		}
	}
	if r := inDir(t, dir, "build"); !strings.Contains(r.err, "◍ reused") {
		t.Fatalf("rebuild did not use the cache: %s", r.err)
	}

	ok(t, "builder", "prune", "-f", "--keep-duration", "1h")
	if r := inDir(t, dir, "build"); !strings.Contains(r.err, "◍ reused") {
		t.Errorf("--keep-duration 1h dropped recent cache: %s", r.err)
	}

	ok(t, "builder", "prune", "-f")
	if !strings.Contains(ok(t, "images"), "bprune-app") {
		t.Fatal("builder prune removed the tagged image")
	}
	if !strings.Contains(ok(t, "volume", "ls"), "kaiten-cache-var-cache-bprune") {
		t.Error("builder prune without -a removed the cache mount")
	}
	if r := inDir(t, dir, "build"); r.code != 0 || strings.Contains(r.err, "◍ reused") {
		t.Errorf("build after prune still reused the cache: %s", r.err)
	}

	ok(t, "builder", "prune", "-a", "-f")
	if strings.Contains(ok(t, "volume", "ls"), "kaiten-cache-var-cache-bprune") {
		t.Error("builder prune -a kept the cache mount")
	}
	if out := ok(t, "run", "--rm", "--network", "none", "bprune-app:latest", "cat", "/built"); out != "built\n" {
		t.Errorf("image after prune: %q", out)
	}
}
