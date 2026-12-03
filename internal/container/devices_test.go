// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package container

import "testing"

func TestParseDevices(t *testing.T) {
	d, err := ParseDevices([]string{"/dev/fuse", "/dev/null:/dev/mynull", "/dev/zero:r", "/dev/full:/dev/f2:rw"}, "")
	if err != nil {
		t.Fatal(err)
	}
	want := []Device{{"/dev/fuse", "/dev/fuse", false}, {"/dev/null", "/dev/mynull", false}, {"/dev/zero", "/dev/zero", true}, {"/dev/full", "/dev/f2", false}}
	for i := range want {
		if d[i] != want[i] {
			t.Errorf("device %d = %+v, want %+v", i, d[i], want[i])
		}
	}
	for _, bad := range []string{"/etc/passwd", "/dev/null:rx", "/dev/null:dev/x", "/dev/a:/dev/b:r:x"} {
		if _, err := ParseDevices([]string{bad}, ""); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, err := ParseDevices(nil, "2"); err == nil {
		t.Error("--gpus 2 accepted")
	}
}

func TestParseUlimits(t *testing.T) {
	u, err := ParseUlimits([]string{"nofile=1024:2048", "nproc=64", "core=-1"})
	if err != nil || len(u) != 3 || u[0] != (Ulimit{"nofile", 1024, 2048}) || u[1] != (Ulimit{"nproc", 64, 64}) || u[2].Hard != -1 {
		t.Fatalf("ParseUlimits = %+v, %v", u, err)
	}
	for _, bad := range []string{"nofile", "files=10", "nofile=10:5", "nofile=x", "nofile=-1:10"} {
		if _, err := ParseUlimits([]string{bad}); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestMountOptionsAreStrict(t *testing.T) {
	for opts, ro := range map[string]bool{"ro": true, "rw": false, "ro,z": true, "Z,rprivate": false, "readonly": true} {
		m, err := ParseMounts([]string{"data:/d:" + opts}, nil)
		if err != nil || m[0].ReadOnly != ro {
			t.Errorf(":%s -> %+v %v", opts, m, err)
		}
	}
	for _, bad := range []string{"data:/d:rox", "data:/d:wro", "data:/d:nosuchopt"} {
		if _, err := ParseMounts([]string{bad}, nil); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
