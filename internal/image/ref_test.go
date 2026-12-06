// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package image

import (
	"os"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/layer"
)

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

func TestOnLoopback(t *testing.T) {
	for source, want := range map[string]bool{
		"localhost:5001/nb/node": true,
		"localhost/app":          true,
		"127.0.0.1:5000/app":     true,
		"[::1]:5000/app":         true,
		"registry-1.docker.io/x": false,
		"192.168.1.10:5000/app":  false,
		"ghcr.io/org/app":        false,
	} {
		if got := onLoopback(source); got != want {
			t.Errorf("onLoopback(%q) = %v, want %v", source, got, want)
		}
	}
}

func TestCompleteBeforeJoin(t *testing.T) {
	setup(t)
	img, err := NewLocal(nil, [][]layer.Entry{files(t, map[string]string{"a": "1"}), files(t, map[string]string{"b": "2"})}, Config{})
	if err != nil {
		t.Fatal(err)
	}
	sources := map[string]string{img.Layers[0]: "localhost:5000/app", img.Layers[1]: "ghcr.io/org/app"}
	for d, source := range sources {
		entries, _ := layer.Load(LayerPath(d))
		os.Remove(LayerPath(d))
		if err := SavePartial(d, entries, Pending{Source: source}); err != nil {
			t.Fatal(err)
		}
	}
	var finished []string
	FinishLayer = func(d string) error { finished = append(finished, sources[d]); return nil }
	defer func() { FinishLayer = nil }()
	CompleteBeforeJoin(img.ID, true)
	if len(finished) != 1 || finished[0] != "localhost:5000/app" {
		t.Fatalf("with a routed network, finished %v, want only the loopback registry's layer", finished)
	}
	finished = nil
	CompleteBeforeJoin(img.ID, false)
	if len(finished) != 2 {
		t.Fatalf("without a route, finished %v, want every partial layer", finished)
	}
}
