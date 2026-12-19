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

func TestVolumePruneKeepsOwnedVolumes(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "kaiten.yml"), []byte(`name: pruneproj
images:
  cached:
    from: `+image+`
    steps:
      - run: touch /var/cache/prune/x
        cache: /var/cache/prune
services:
  db:
    image: `+image+`
    init: true
    command: sleep 600
    volumes: [db:/db]
`), 0o644)
	defer inDir(t, dir, "down", "-v")
	if r := inDir(t, dir, "build", "cached"); r.code != 0 {
		t.Fatalf("build: %s", r.err)
	}
	if r := inDir(t, dir, "up", "-d"); r.code != 0 {
		t.Fatalf("up: %s", r.err)
	}
	inDir(t, dir, "down")
	ok(t, "run", "--rm", "--network", "none", "-v", "loose:/x", image, "true")
	ok(t, "volume", "create", "made")

	ls := ok(t, "volume", "ls")
	for _, want := range []string{"project pruneproj", "build cache /var/cache/prune"} {
		if !strings.Contains(ls, want) {
			t.Errorf("volume ls misses owner %q:\n%s", want, ls)
		}
	}

	ok(t, "volume", "prune", "--force")
	ls = ok(t, "volume", "ls")
	names := map[string]bool{}
	for _, line := range strings.Split(ls, "\n") {
		if f := strings.Fields(line); len(f) > 1 {
			names[f[1]] = true
		}
	}
	for _, gone := range []string{"loose", "made"} {
		if names[gone] {
			t.Errorf("prune kept unowned volume %s:\n%s", gone, ls)
		}
	}
	for _, kept := range []string{"pruneproj_db", "kaiten-cache-var-cache-prune"} {
		if !strings.Contains(ls, kept) {
			t.Errorf("prune removed owned volume %s", kept)
		}
	}

	ok(t, "volume", "prune", "--all", "-f")
	ls = ok(t, "volume", "ls")
	for _, gone := range []string{"pruneproj_db", "kaiten-cache-var-cache-prune"} {
		if strings.Contains(ls, gone) {
			t.Errorf("prune --all kept %s", gone)
		}
	}
}
