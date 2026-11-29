// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package passwd

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLookup(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "etc"), 0o755)
	os.WriteFile(filepath.Join(root, "etc/passwd"), []byte("root:x:0:0:root:/root:/bin/sh\nnginx:x:101:101:nginx:/var/cache/nginx:/sbin/nologin\n"), 0o644)
	os.WriteFile(filepath.Join(root, "etc/group"), []byte("root:x:0:\nnginx:x:101:\nwww:x:33:nginx\n"), 0o644)

	cases := []struct {
		spec     string
		uid, gid uint32
		home     string
	}{
		{"", 0, 0, "/root"},
		{"nginx", 101, 101, "/var/cache/nginx"},
		{"101:www", 101, 33, "/var/cache/nginx"},
		{"5000", 5000, 5000, "/"},
		{"5000:5001", 5000, 5001, "/"},
	}
	for _, c := range cases {
		u, err := Lookup(root, c.spec)
		if err != nil {
			t.Fatalf("%q: %v", c.spec, err)
		}
		if u.UID != c.uid || u.GID != c.gid || u.Home != c.home {
			t.Errorf("%q: got %+v", c.spec, u)
		}
	}

	u, _ := Lookup(root, "nginx")
	if !slices.Contains(u.Groups, 33) {
		t.Errorf("supplementary group missing: %v", u.Groups)
	}
	if _, err := Lookup(root, "nobody"); err == nil {
		t.Error("unknown user name accepted")
	}
}
