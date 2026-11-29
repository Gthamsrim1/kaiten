// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package fsutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSecureJoinStaysInRoot(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "usr/lib"), 0o755)
	os.Symlink("/etc/passwd", filepath.Join(root, "abs"))
	os.Symlink("../../../../..", filepath.Join(root, "up"))
	os.Symlink("usr/lib", filepath.Join(root, "lib"))
	os.Symlink("loop", filepath.Join(root, "loop"))

	cases := map[string]string{
		"/abs":       "etc/passwd",
		"/up/etc":    "etc",
		"/lib/x":     "usr/lib/x",
		"/../../etc": "etc",
		"/new/dir":   "new/dir",
	}
	for in, want := range cases {
		got, err := SecureJoin(root, in)
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if got != filepath.Join(root, want) {
			t.Errorf("%s: got %s, want %s", in, got, filepath.Join(root, want))
		}
	}
	if _, err := SecureJoin(root, "/loop"); err == nil {
		t.Error("symlink loop not detected")
	}
}
