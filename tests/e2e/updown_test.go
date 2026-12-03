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

func TestUpOrphansAndDownRmi(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	write := func(withWeb bool) {
		yml := "name: e2eud\nimages:\n  app:\n    from: " + image + "\n    steps:\n      - run: echo built > /built\nservices:\n" +
			"  db:\n    image: " + image + "\n    init: true\n    command: sleep 600\n" +
			"  cache:\n    image: " + image + "\n    init: true\n    command: sleep 600\n"
		if withWeb {
			yml += "  web:\n    image: app\n    init: true\n    command: sleep 600\n    after: [db, cache]\n"
		}
		os.WriteFile(filepath.Join(dir, "kaiten.yml"), []byte(yml), 0o644)
	}
	write(true)
	if r := inDir(t, dir, "up", "-d"); r.code != 0 {
		t.Fatalf("up: %s", r.err)
	}
	defer inDir(t, dir, "down")
	for _, n := range []string{"e2eud-db", "e2eud-cache", "e2eud-web"} {
		if s := inspectState(t, n).State.Status; s != "running" {
			t.Errorf("%s is %s", n, s)
		}
	}

	write(false)
	r := inDir(t, dir, "up", "-d")
	if r.code != 0 || !strings.Contains(r.out+r.err, "orphan") || inspectState(t, "e2eud-web").State.Status != "running" {
		t.Errorf("up without the web service: %d %s", r.code, r.out+r.err)
	}
	if r := inDir(t, dir, "up", "-d", "--remove-orphans"); r.code != 0 {
		t.Fatalf("up --remove-orphans: %s", r.err)
	}
	if r := k(t, "", "inspect", "e2eud-web"); r.code == 0 {
		t.Error("--remove-orphans kept the orphan")
	}

	write(true)
	inDir(t, dir, "up", "-d")
	if r := inDir(t, dir, "down", "--rmi", "local"); r.code != 0 {
		t.Fatalf("down --rmi local: %s", r.err)
	}
	if r := k(t, "", "inspect", "--type", "image", "e2eud-app:latest"); r.code == 0 {
		t.Error("--rmi local kept the project's image")
	}
	if r := k(t, "", "inspect", "--type", "image", image); r.code != 0 {
		t.Error("--rmi local removed a pulled image")
	}
	if out := ok(t, "ps", "-a", "--filter", "label=kaiten.project=e2eud", "-q"); out != "" {
		t.Errorf("down left containers: %q", out)
	}
}
