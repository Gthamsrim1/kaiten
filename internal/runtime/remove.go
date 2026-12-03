// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func RemoveTree(dir string) error {
	dir = filepath.Clean(dir)
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return err
	}
	s := bufio.NewScanner(f)
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) > 4 && strings.HasPrefix(fields[4]+"/", dir+"/") {
			f.Close()
			return fmt.Errorf("refusing to remove %s: %s is still mounted", dir, fields[4])
		}
	}
	f.Close()
	return os.RemoveAll(dir)
}

func Remove(dir string) error {
	if err := RemoveTree(dir); err == nil {
		return nil
	}
	return InNamespace("rm", dir)
}

func NSMain(args []string) error {
	_, status, err := ChildReady()
	if err != nil {
		return err
	}
	defer status.Close()

	switch {
	case len(args) == 2 && args[0] == "rm":
		err = RemoveTree(args[1])
	case len(args) == 3 && args[0] == "commit":
		_, err = commitUpper(args[1], args[2])
	default:
		err = fmt.Errorf("unknown namespace operation %q", args)
	}
	if err != nil {
		fmt.Fprintln(status, err)
		return err
	}
	fmt.Fprintln(status, "ok")
	return nil
}
