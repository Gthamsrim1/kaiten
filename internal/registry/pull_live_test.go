// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"os"
	"testing"
)

func TestLivePull(t *testing.T) {
	name := os.Getenv("KAITEN_PULL")
	if name == "" {
		t.Skip("set KAITEN_PULL")
	}
	img, err := Pull(name, os.Stdout)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v", img)
}
