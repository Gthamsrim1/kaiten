// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import "testing"

func TestHasSum(t *testing.T) {
	list := []byte("aaa  kaiten-linux-amd64\nbbb *kaiten-linux-arm64\nccc  kaiten_0.4.0_amd64.deb\n")
	for _, c := range []struct {
		name, sum string
		want      bool
	}{
		{"kaiten-linux-amd64", "aaa", true},
		{"kaiten-linux-arm64", "bbb", true},
		{"kaiten-linux-amd64", "bbb", false},
		{"kaiten-linux", "aaa", false},
	} {
		if got := hasSum(list, c.name, c.sum); got != c.want {
			t.Errorf("hasSum(%s, %s) = %v", c.name, c.sum, got)
		}
	}
}
