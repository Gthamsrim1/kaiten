// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"golang.org/x/sys/unix"
)

func Diff(c *container.Container) error { return InNamespace("diff", c.ID) }

type change struct {
	kind byte
	path string
	keep bool
}

func printDiff(id string) error {
	c, err := container.Load(id)
	if err != nil {
		return err
	}
	img, err := image.Get(c.Config.ImageID)
	if err != nil {
		return err
	}
	tree, err := image.Tree(img)
	if err != nil {
		return err
	}
	skip := []string{"/dev", "/proc", "/sys", "/etc/hosts", "/etc/hostname", "/etc/resolv.conf"}
	for _, m := range c.Config.Mounts {
		skip = append(skip, filepath.Clean(m.Target))
	}
	list, err := changes(container.Dir(id, "upper"), tree, skip)
	for _, ch := range list {
		if ch.keep {
			fmt.Printf("%c %s\n", ch.kind, ch.path)
		}
	}
	return err
}

func changes(upper string, tree *layer.Node, skip []string) ([]*change, error) {
	var out []*change
	seen := map[string]*change{}
	add := func(kind byte, path string, keep bool) {
		ch := &change{kind, path, keep}
		seen[path], out = ch, append(out, ch)
		for p := filepath.Dir(path); keep && p != "/"; p = filepath.Dir(p) {
			if seen[p] != nil {
				seen[p].keep = true
			}
		}
	}
	err := filepath.WalkDir(upper, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == upper {
			return err
		}
		path := "/" + p[len(upper)+1:]
		if slices.Contains(skip, path) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		st := info.Sys().(*syscall.Stat_t)
		below := layer.Lookup(tree, path)
		switch {
		case st.Mode&syscall.S_IFMT == syscall.S_IFCHR && st.Rdev == 0:
			add('D', path, true)
		case below == nil:
			add('A', path, true)
		case d.IsDir() && below.Entry.Kind == layer.Dir:
			add('C', path, st.Mode&0o7777 != below.Entry.Mode&0o7777)
			var opaque [1]byte
			if n, _ := unix.Lgetxattr(p, "user.overlay.opaque", opaque[:]); n == 1 && opaque[0] == 'y' {
				for name := range below.Children {
					if _, err := os.Lstat(filepath.Join(p, name)); err != nil {
						add('D', filepath.Join(path, name), true)
					}
				}
			}
		default:
			add('C', path, true)
		}
		return nil
	})
	slices.SortStableFunc(out, func(a, b *change) int {
		if a.path < b.path {
			return -1
		}
		return 1
	})
	return out, err
}
