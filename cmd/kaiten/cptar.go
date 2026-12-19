// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/Gthamsrim1/kaiten/internal/fsutil"
)

func writeTar(w io.Writer, src, base string, skip map[string]bool) error {
	tw := tar.NewWriter(w)
	err := filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if p == base {
			return nil
		}
		if rel, _ := filepath.Rel(base, p); skip[rel] {
			if info.IsDir() {
				hdr := &tar.Header{Name: filepath.ToSlash(rel) + "/", Typeflag: tar.TypeDir, Mode: int64(info.Mode().Perm()), ModTime: info.ModTime()}
				if err := tw.WriteHeader(hdr); err != nil {
					return err
				}
				return filepath.SkipDir
			}
			return nil
		}
		link := ""
		if info.Mode()&os.ModeSymlink != 0 {
			if link, err = os.Readlink(p); err != nil {
				return err
			}
		}
		hdr, err := tar.FileInfoHeader(nameless{info}, link)
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(base, p)
		hdr.Name = filepath.ToSlash(rel)
		if info.IsDir() {
			hdr.Name += "/"
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			f, err := os.Open(p)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = io.Copy(tw, f)
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	return tw.Close()
}

type nameless struct{ os.FileInfo }

func (nameless) Uname() (string, error) { return "", nil }
func (nameless) Gname() (string, error) { return "", nil }

func extractTar(r io.Reader, dst string, archive bool) error {
	if info, err := os.Stat(dst); err != nil || !info.IsDir() {
		return fmt.Errorf("destination %s must be an existing directory when copying from a tar stream", dst)
	}
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		target, err := fsutil.SecureJoin(dst, hdr.Name)
		if err != nil {
			return err
		}
		if target == dst {
			continue
		}
		mode := os.FileMode(hdr.Mode).Perm()
		switch hdr.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(target, mode|0o700)
		case tar.TypeReg:
			err = writeEntry(tr, target, mode)
		case tar.TypeSymlink:
			os.Remove(target)
			err = os.Symlink(hdr.Linkname, target)
		case tar.TypeLink:
			var from string
			if from, err = fsutil.SecureJoin(dst, hdr.Linkname); err == nil {
				os.Remove(target)
				err = os.Link(from, target)
			}
		default:
			continue
		}
		if err != nil {
			return fmt.Errorf("%s: %w", hdr.Name, err)
		}
		uid, gid := 0, 0
		if archive {
			uid, gid = hdr.Uid, hdr.Gid
		}
		os.Lchown(target, uid, gid)
		if hdr.Typeflag != tar.TypeSymlink {
			os.Chmod(target, os.FileMode(hdr.Mode)&os.ModePerm|tarSpecial(hdr.Mode))
		}
	}
}

func tarSpecial(mode int64) os.FileMode {
	var m os.FileMode
	if mode&0o4000 != 0 {
		m |= os.ModeSetuid
	}
	if mode&0o2000 != 0 {
		m |= os.ModeSetgid
	}
	if mode&0o1000 != 0 {
		m |= os.ModeSticky
	}
	return m
}

func writeEntry(r io.Reader, target string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	os.Remove(target)
	f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_EXCL|syscall.O_NOFOLLOW, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func mountPoints(root string) map[string]bool {
	info, prefix := "/proc/self/mountinfo", filepath.Clean(root)
	if pid, ok := strings.CutPrefix(prefix, "/proc/"); ok && strings.HasSuffix(pid, "/root") {
		info, prefix = "/proc/"+strings.TrimSuffix(pid, "/root")+"/mountinfo", "/"
	}
	data, _ := os.ReadFile(info)
	out := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) < 5 {
			continue
		}
		if rel, err := filepath.Rel(prefix, f[4]); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			out[rel] = true
		}
	}
	return out
}
