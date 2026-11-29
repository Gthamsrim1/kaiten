// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package fsutil

import (
	"io"
	"os"
	"path/filepath"
	"syscall"
)

func CopyTree(src, dst string) error { return copyTree(src, dst, -1, -1) }

func CopyTreeAs(src, dst string, uid, gid int) error { return copyTree(src, dst, uid, gid) }

func copyTree(src, dst string, uid, gid int) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		out := filepath.Join(dst, rel)
		st := info.Sys().(*syscall.Stat_t)

		switch {
		case info.IsDir():
			if err := os.MkdirAll(out, info.Mode().Perm()); err != nil {
				return err
			}
		case info.Mode()&os.ModeSymlink != 0:
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			if err := os.Symlink(link, out); err != nil {
				return err
			}
		case info.Mode().IsRegular():
			if err := copyFile(p, out, info.Mode().Perm()); err != nil {
				return err
			}
		default:
			return nil
		}
		if uid >= 0 {
			os.Lchown(out, uid, gid)
		} else {
			os.Lchown(out, int(st.Uid), int(st.Gid))
		}
		if info.Mode()&os.ModeSymlink == 0 {
			os.Chmod(out, info.Mode())
		}
		return nil
	})
}

func copyFile(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
