// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layer

import (
	"fmt"
	"os"
	"path"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"golang.org/x/sys/unix"
)

func Extract(entries []Entry, dir string, st *cas.Store) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, e := range entries {
		if err := extract(root, e, st); err != nil {
			return fmt.Errorf("%s: %w", e.Path, err)
		}
	}
	for i := len(entries) - 1; i >= 0; i-- {
		if entries[i].Kind == Dir {
			if err := finishEntry(root, entries[i]); err != nil {
				return fmt.Errorf("%s: %w", entries[i].Path, err)
			}
		}
	}
	return nil
}

func name(e Entry) string {
	if e.Path == "" {
		return "."
	}
	return e.Path
}

func extract(root *os.Root, e Entry, st *cas.Store) error {
	switch e.Kind {
	case Dir:
		return root.MkdirAll(name(e), 0o700)
	case Reg:
		f, err := root.OpenFile(e.Path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		for _, c := range e.Chunks {
			data, err := st.Get(c.Hash, c.Length)
			if err == nil {
				_, err = f.Write(data)
			}
			if err != nil {
				f.Close()
				return err
			}
		}
		if err := f.Close(); err != nil {
			return err
		}
	case Symlink:
		if err := root.Symlink(e.Link, e.Path); err != nil {
			return err
		}
		return root.Lchown(e.Path, int(e.UID), int(e.GID))
	case Hardlink:
		return root.Link(e.Link, e.Path)
	case Fifo:
		parent, err := root.Open(path.Dir(e.Path))
		if err != nil {
			return err
		}
		defer parent.Close()
		if err := unix.Mkfifoat(int(parent.Fd()), path.Base(e.Path), 0o600); err != nil {
			return err
		}
	default:
		return fmt.Errorf("device files cannot be restored")
	}
	return finishEntry(root, e)
}

func finishEntry(root *os.Root, e Entry) error {
	n := name(e)
	if err := root.Lchown(n, int(e.UID), int(e.GID)); err != nil {
		return err
	}
	if e.Kind != Fifo && len(e.Xattrs) > 0 {
		f, err := root.Open(n)
		if err != nil {
			return err
		}
		defer f.Close()
		for k, v := range e.Xattrs {
			if err := unix.Fsetxattr(int(f.Fd()), k, v, 0); err != nil {
				return fmt.Errorf("set %s: %w", k, err)
			}
		}
	}
	mode := os.FileMode(e.Mode & 0o777)
	for bit, m := range map[uint32]os.FileMode{0o4000: os.ModeSetuid, 0o2000: os.ModeSetgid, 0o1000: os.ModeSticky} {
		if e.Mode&bit != 0 {
			mode |= m
		}
	}
	if err := root.Chmod(n, mode); err != nil {
		return err
	}
	t := time.Unix(e.Mtime, 0)
	return root.Chtimes(n, t, t)
}
