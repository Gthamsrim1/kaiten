// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package platform

import (
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	for in, want := range map[string]string{"": "linux/" + goruntime.GOARCH, "linux/arm64": "linux/arm64", "arm64": "linux/arm64",
		"linux/arm64/v8": "linux/arm64", "linux/arm/v7": "linux/arm/v7", "Linux/x86_64": "linux/amd64"} {
		if p, err := Parse(in); err != nil || p.String() != want {
			t.Errorf("%q: %s %v", in, p, err)
		}
	}
	for _, bad := range []string{"windows/amd64", "linux/", "linux/a/b/c", "linux/amd64,linux/arm64", "linux/ar m"} {
		if p, err := Parse(bad); err == nil {
			t.Errorf("%q accepted as %s", bad, p)
		}
	}
}

func TestRunnable(t *testing.T) {
	dir := t.TempDir()
	write := func(name, state, flags, machine string) {
		os.WriteFile(filepath.Join(dir, name), []byte(state+"\ninterpreter /usr/bin/qemu\nflags: "+flags+"\noffset 0\nmagic 7f454c460201010000000000000000000200"+machine+"00\nmask ff\n"), 0o644)
	}
	if err := runnable(goruntime.GOARCH, dir); err != nil {
		t.Error(err)
	}
	if err := runnable("s390x", dir); err == nil || !strings.Contains(err.Error(), "install QEMU") {
		t.Errorf("no emulator: %v", err)
	}
	write("other", "enabled", "POCF", "f300")
	write("off", "disabled", "F", "0016")
	if runnable("s390x", dir) == nil {
		t.Error("accepted an emulator for another machine or a disabled one")
	}
	write("qemu-s390x", "enabled", "OC", "0016")
	if err := runnable("s390x", dir); err == nil || !strings.Contains(err.Error(), "F flag") {
		t.Errorf("emulator outside the container: %v", err)
	}
	write("qemu-s390x", "enabled", "OCF", "0016")
	if err := runnable("s390x", dir); err != nil {
		t.Error(err)
	}
}
