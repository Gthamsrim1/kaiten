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

type Tree interface {
	Lstat(name string) (os.FileInfo, error)
	Open(name string) (*os.File, error)
	Readlink(name string) (string, error)
	MkdirAll(name string, perm os.FileMode) error
	Symlink(target, name string) error
	OpenFile(name string, flag int, perm os.FileMode) (*os.File, error)
	Lchown(name string, uid, gid int) error
}

type Host struct{}

func (Host) Lstat(name string) (os.FileInfo, error)       { return os.Lstat(name) }
func (Host) Open(name string) (*os.File, error)           { return os.Open(name) }
func (Host) Readlink(name string) (string, error)         { return os.Readlink(name) }
func (Host) MkdirAll(name string, perm os.FileMode) error { return os.MkdirAll(name, perm) }
func (Host) Symlink(target, name string) error            { return os.Symlink(target, name) }
func (Host) Lchown(name string, uid, gid int) error       { return os.Lchown(name, uid, gid) }
func (Host) OpenFile(name string, flag int, perm os.FileMode) (*os.File, error) {
	return os.OpenFile(name, flag, perm)
}

func CopyTree(src, dst string) error { return CopyBetween(Host{}, src, Host{}, dst, -1, -1) }

func CopyBetween(from Tree, src string, to Tree, dst string, uid, gid int) error {
	info, err := from.Lstat(src)
	if err != nil {
		return err
	}
	owner := func() {
		if st := info.Sys().(*syscall.Stat_t); uid < 0 {
			to.Lchown(dst, int(st.Uid), int(st.Gid))
		} else {
			to.Lchown(dst, uid, gid)
		}
	}

	switch {
	case info.IsDir():
		if err := to.MkdirAll(dst, info.Mode().Perm()); err != nil {
			return err
		}
		owner()
		if d, err := to.Open(dst); err == nil {
			d.Chmod(info.Mode())
			d.Close()
		}
		dir, err := from.Open(src)
		if err != nil {
			return err
		}
		names, err := dir.Readdirnames(-1)
		dir.Close()
		for _, name := range names {
			if err := CopyBetween(from, filepath.Join(src, name), to, filepath.Join(dst, name), uid, gid); err != nil {
				return err
			}
		}
		return err

	case info.Mode()&os.ModeSymlink != 0:
		link, err := from.Readlink(src)
		if err == nil {
			err = to.Symlink(link, dst)
		}
		if err == nil {
			owner()
		}
		return err

	case info.Mode().IsRegular():
		return copyFile(from, src, to, dst, info.Mode(), owner)
	}
	return nil
}

func copyFile(from Tree, src string, to Tree, dst string, mode os.FileMode, owner func()) error {
	in, err := from.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := to.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode.Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	owner()
	out.Chmod(mode)
	return out.Close()
}
