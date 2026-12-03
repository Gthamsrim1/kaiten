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

func TestVolumeNamesStayInsideTheStore(t *testing.T) {
	setup(t)
	root := os.Getenv("KAITEN_ROOT")
	outside := filepath.Join(filepath.Dir(root), "outside")
	os.MkdirAll(outside, 0o755)
	sentinel := filepath.Join(outside, "keep")
	os.WriteFile(sentinel, []byte("keep"), 0o644)

	for _, name := range []string{"..", ".", "../outside", "x/../..", "a/b"} {
		for _, sub := range []string{"rm", "create", "inspect"} {
			if r := k(t, "", "volume", sub, name); r.code == 0 {
				t.Errorf("volume %s %q succeeded", sub, name)
			}
		}
	}
	if r := k(t, "", "run", "--rm", "--network", "none", "-v", "x/../../outside:/data", image, "true"); r.code == 0 {
		t.Error("run accepted a volume name that leaves the store")
	}

	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "kaiten.yml"), []byte("name: esc\nservices:\n  a:\n    image: "+image+
		"\n    command: sleep 60\n    volumes: [\"x/../../../outside:/data\"]\n"), 0o644)
	if r := inDir(t, dir, "up", "-d"); r.code == 0 {
		inDir(t, dir, "down")
		t.Error("up accepted a volume name that leaves the store")
	}
	if r := inDir(t, dir, "down", "-v"); r.code == 0 {
		t.Error("down -v accepted a volume name that leaves the store")
	}

	if !exists(sentinel) {
		t.Fatal("a file outside the store was deleted")
	}
	if !exists(filepath.Join(root, "images")) || strings.TrimSpace(ok(t, "images", "-q")) == "" {
		t.Fatal("the image store was deleted")
	}
}
