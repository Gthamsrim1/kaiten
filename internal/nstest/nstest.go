// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package nstest

import (
	"os"
	"os/exec"
	"testing"
)

const env = "KAITEN_NSTEST"

func Inside(t *testing.T, net bool) bool {
	t.Helper()
	if os.Getenv(env) == t.Name() {
		return true
	}
	unshare, err := exec.LookPath("unshare")
	if err != nil {
		t.Skip("unshare not available")
	}
	if exec.Command(unshare, "-Ur", "true").Run() != nil {
		t.Skip("user namespaces are not available")
	}

	flags := "-Urm"
	if net {
		flags += "n"
	}
	cmd := exec.Command(unshare, flags, os.Args[0], "-test.run", "^"+t.Name()+"$", "-test.v", "-test.count=1")

	cmd.Env = append(os.Environ(), env+"="+t.Name(), "GOCOVERDIR=")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("in namespace: %v\n%s", err, out)
	}
	t.Logf("in namespace:\n%s", out)
	return false
}
