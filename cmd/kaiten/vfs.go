// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Gthamsrim1/kaiten/internal/content"
	"github.com/Gthamsrim1/kaiten/internal/persist"
	"github.com/Gthamsrim1/kaiten/internal/tree"
)

func cmdVFS(args []string) {
	cmd := newCommand("vfs", "[--repo DIR] snapshots|log|checkout ID|gc|import ROOTFS")
	repo := cmd.string("repo", "./kaiten-data", "repository path")
	args = cmd.parse(args)
	if len(args) == 0 {
		cmd.Usage()
		os.Exit(1)
	}

	var err error
	switch args[0] {
	case "snapshots":
		var snaps []persist.SnapshotInfo
		if snaps, err = persist.ListSnapshots(*repo); err == nil {
			for _, s := range snaps {
				prefix := map[bool]string{true: "*", false: " "}[s.IsHEAD]
				if s.ParentID == nil {
					fmt.Printf("%s %s\n", prefix, s.ID)
				} else {
					fmt.Printf("%s %s <- %s\n", prefix, s.ID, *s.ParentID)
				}
			}
		}
	case "log":
		var history []persist.SnapshotInfo
		if history, err = persist.Log(*repo); err == nil {
			for i, s := range history {
				fmt.Printf("%s %s\n", map[bool]string{true: "*", false: " "}[s.IsHEAD], s.ID)
				if i != len(history)-1 {
					fmt.Println("│")
				}
			}
		}
	case "checkout":
		if len(args) != 2 {
			fatalf("usage: kaiten vfs checkout <snapshot-id>")
		}
		err = persist.Checkout(*repo, args[1])
	case "gc":
		err = persist.GC(*repo)
	case "import":
		if len(args) != 2 {
			fatalf("usage: kaiten vfs import <rootfs>")
		}
		err = vfsImport(*repo, args[1])
	default:
		cmd.Usage()
		os.Exit(1)
	}
	if err != nil {
		fatal(err)
	}
}

func vfsImport(repo, root string) error {
	kfs := tree.New()
	dirs := map[string]*tree.Directory{".": kfs.Root}

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || rel == "." {
			return err
		}
		parent := dirs[filepath.Dir(rel)]
		info, err := d.Info()
		if err != nil {
			return err
		}

		switch {
		case d.IsDir():
			dir, err := parent.CreateDirectory(filepath.Base(rel), uint32(info.Mode().Perm()))
			dirs[rel] = dir
			return err
		case d.Type().IsRegular():
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			_, err = parent.CreateFile(filepath.Base(rel), content.Memory(data), uint32(info.Mode().Perm()))
			return err
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			_, err = parent.CreateSymlink(filepath.Base(rel), target)
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	return persist.Commit(repo, kfs)
}
