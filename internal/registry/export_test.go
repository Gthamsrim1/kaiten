// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import "testing"

type TestRegistry struct{ f *fakeRegistry }

func NewTestRegistry(t *testing.T) *TestRegistry {
	setup(t)
	return &TestRegistry{newFake(t, "")}
}

func (r *TestRegistry) Host() string { return r.f.host() }

func (r *TestRegistry) PublishChunked(t *testing.T, tag string, files, evil map[string]string) {
	publishChunked(t, r.f, tag, files, evil)
}

func (r *TestRegistry) Traffic() (ranges, ranged, full int) {
	r.f.mu.Lock()
	defer r.f.mu.Unlock()
	return r.f.ranges, r.f.ranged, r.f.full
}

func Noise(seed uint64, n int) string { return noise(seed, n) }
