// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package image

import "testing"

func TestParseRef(t *testing.T) {
	cases := []struct{ in, registry, repo, ref, name string }{
		{"nginx", "docker.io", "library/nginx", "latest", "nginx:latest"},
		{"nginx:1.27-alpine", "docker.io", "library/nginx", "1.27-alpine", "nginx:1.27-alpine"},
		{"bitnami/redis:7", "docker.io", "bitnami/redis", "7", "bitnami/redis:7"},
		{"ghcr.io/owner/app", "ghcr.io", "owner/app", "latest", "ghcr.io/owner/app:latest"},
		{"localhost:5000/app:dev", "localhost:5000", "app", "dev", "localhost:5000/app:dev"},
		{"alpine@sha256:abc", "docker.io", "library/alpine", "sha256:abc", "alpine@sha256:abc"},
	}
	for _, c := range cases {
		r, err := ParseRef(c.in)
		if err != nil {
			t.Fatalf("%s: %v", c.in, err)
		}
		if r.Registry != c.registry || r.Repo != c.repo || r.Reference() != c.ref || r.Name() != c.name {
			t.Errorf("%s: got %+v name=%s", c.in, r, r.Name())
		}
	}
	if _, err := ParseRef("Nginx"); err == nil {
		t.Error("uppercase repository accepted")
	}
}
