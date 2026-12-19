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

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/events"
	"github.com/Gthamsrim1/kaiten/internal/home"
)

func Mounted(dir string) error {
	dir = filepath.Clean(dir)
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) > 4 && strings.HasPrefix(fields[4]+"/", dir+"/") {
			return fmt.Errorf("refusing to remove %s: %s is still mounted", dir, fields[4])
		}
	}
	return nil
}

func RemoveTree(dir string) error {
	if err := Mounted(dir); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Clean(dir))
}

func Remove(dir string) error {
	record := Removal(dir)
	err := RemoveTree(dir)
	if err != nil {
		err = InNamespace("rm", dir)
	}
	if err == nil {
		record()
	}
	return err
}

func Removal(dir string) (record func()) {
	name := filepath.Base(dir)
	switch filepath.Dir(filepath.Clean(dir)) {
	case home.Path("containers"):
		if c, err := container.Load(name); err == nil {
			return func() { c.Event("destroy") }
		}
	case home.Path("volumes"):
		return func() { events.Record("volume", "destroy", name, events.Named(name)) }
	}
	return func() {}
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
	case len(args) > 1 && args[0] == "size":
		for _, dir := range args[1:] {
			n, _ := treeSize(dir)
			fmt.Println(n)
		}
	case len(args) == 3 && args[0] == "commit":
		_, err = commitUpper(args[1], args[2])
	case len(args) == 2 && args[0] == "diff":
		err = printDiff(args[1])
	case len(args) == 4 && args[0] == "snapshot":
		err = saveTree(args[1], args[2], args[3])
	case len(args) == 4 && args[0] == "restore":
		err = restoreTree(args[1], args[2], args[3])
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
