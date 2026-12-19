// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

func replaceBinary(self string, bin []byte, tag string) error {
	tmp, err := os.CreateTemp(filepath.Dir(self), ".kaiten-update-")
	if err != nil {
		return fmt.Errorf("cannot write to %s (%w); run it with sudo or reinstall", filepath.Dir(self), err)
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(bin); err == nil {
		err = tmp.Chmod(0o755)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if err := errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	out, err := exec.Command(tmp.Name(), "version", "--short").Output()
	if got := strings.TrimSpace(string(out)); err != nil || got != "kaiten "+strings.TrimPrefix(tag, "v") {
		return fmt.Errorf("the binary published as %s says it is %q; not installing it", tag, got)
	}
	return os.Rename(tmp.Name(), self)
}

func older(tag, than string) bool {
	parse := func(v string) (n [3]int) {
		fmt.Sscanf(strings.TrimPrefix(v, "v"), "%d.%d.%d", &n[0], &n[1], &n[2])
		return n
	}
	a, b := parse(tag), parse(than)
	return slices.Compare(a[:], b[:]) < 0
}
