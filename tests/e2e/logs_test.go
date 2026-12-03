// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLogsStreamsTailAndRotation(t *testing.T) {
	setup(t)
	ok(t, "run", "--name", "logs1", "--network", "none", "--log-opt", "max-size=4k,max-file=2", image,
		"sh", "-c", "echo out; echo err >&2; i=0; while [ $i -lt 400 ]; do echo line$i; i=$((i+1)); done")
	defer k(t, "", "rm", "-f", "logs1")

	if out := ok(t, "logs", "--tail", "2", "logs1"); out != "line398\nline399\n" {
		t.Errorf("--tail 2 = %q", out)
	}
	r := k(t, "", "logs", "--tail", "3", "-t", "logs1")
	if !strings.Contains(r.out, "── exit 0") || !strings.Contains(r.out, "line399") {
		t.Errorf("-t misses the exit event or lines:\n%s", r.out)
	}
	if f := strings.Fields(strings.Split(r.out, "\n")[0]); len(f) < 2 {
		t.Errorf("no timestamp: %q", r.out)
	} else if _, err := time.Parse(time.RFC3339Nano, f[0]); err != nil {
		t.Errorf("timestamp %q: %v", f[0], err)
	}

	root := os.Getenv("KAITEN_ROOT")
	logs, _ := filepath.Glob(filepath.Join(root, "containers", inspectState(t, "logs1").ID, "container.log*"))
	if len(logs) != 2 {
		t.Errorf("kept %d log files, want 2", len(logs))
	}
	var total int64
	for _, l := range logs {
		st, _ := os.Stat(l)
		total += st.Size()
	}
	if total > 3*4096 {
		t.Errorf("rotation kept %d bytes of logs, limit is 2 x 4 KiB", total)
	}

	ok(t, "run", "--name", "logs2", "--network", "none", image, "sh", "-c", "echo out; echo err >&2")
	defer k(t, "", "rm", "-f", "logs2")
	r = k(t, "", "logs", "logs2")
	if r.out != "out\n" || r.err != "err\n" {
		t.Errorf("stdout %q stderr %q", r.out, r.err)
	}
	if out := ok(t, "logs", "--since", "1h", "logs2"); out != "out\n" {
		t.Errorf("--since 1h = %q", out)
	}
	if out := ok(t, "logs", "--until", "1h", "logs2"); out != "" {
		t.Errorf("--until 1h ago = %q", out)
	}
}
