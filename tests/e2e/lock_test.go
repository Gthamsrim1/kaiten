// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestConcurrentUpCreatesOneStack(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "kaiten.yml"), []byte("name: race\nservices:\n  a:\n    image: "+image+
		"\n    init: true\n    command: sleep 600\n  b:\n    image: "+image+"\n    init: true\n    command: sleep 600\n"), 0o644)
	defer inDir(t, dir, "down")
	var wg sync.WaitGroup
	codes := make([]int, 4)
	for i := range codes {
		wg.Go(func() { codes[i] = inDir(t, dir, "up", "-d").code })
	}
	wg.Wait()
	for i, c := range codes {
		if c != 0 {
			t.Errorf("up %d exited %d", i, c)
		}
	}
	if n := strings.Count(ok(t, "ps", "-a"), "race-"); n != 2 {
		t.Errorf("%d containers after 4 concurrent ups, want 2:\n%s", n, ok(t, "ps", "-a"))
	}
}
