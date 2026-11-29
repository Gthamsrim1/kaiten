// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package fsutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCopyTree(t *testing.T) {
	src := t.TempDir()
	os.MkdirAll(filepath.Join(src, "a/b"), 0o750)
	os.WriteFile(filepath.Join(src, "a/b/f"), []byte("data"), 0o640)
	os.WriteFile(filepath.Join(src, "run.sh"), []byte("#!/bin/sh"), 0o755)
	os.Symlink("a/b/f", filepath.Join(src, "link"))

	dst := filepath.Join(t.TempDir(), "new")
	if err := CopyTree(src, dst); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "a/b/f")); string(b) != "data" {
		t.Errorf("content %q", b)
	}
	for p, want := range map[string]os.FileMode{"a": 0o750 | os.ModeDir, "a/b/f": 0o640, "run.sh": 0o755} {
		if info, err := os.Stat(filepath.Join(dst, p)); err != nil || info.Mode() != want {
			t.Errorf("%s: mode %v, want %v (%v)", p, info.Mode(), want, err)
		}
	}
	if target, err := os.Readlink(filepath.Join(dst, "link")); err != nil || target != "a/b/f" {
		t.Errorf("symlink %q %v", target, err)
	}

	file := filepath.Join(t.TempDir(), "single")
	if err := CopyTree(filepath.Join(src, "run.sh"), file); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(file); string(b) != "#!/bin/sh" {
		t.Error("single-file copy failed")
	}
	if err := CopyTree(filepath.Join(src, "missing"), dst); err == nil {
		t.Error("missing source accepted")
	}
}
