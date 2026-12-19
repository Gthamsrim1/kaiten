// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/fsutil"
	"golang.org/x/sys/unix"
)

func copyIn(root, dir, src, dst string, archive bool) error {
	uid, gid := 0, 0
	if archive {
		uid, gid = -1, -1
	}
	switch {
	case dir == "export":
		skip := mountPoints(root)
		if err := enterRoot(root); err != nil {
			return err
		}
		return writeTar(os.Stdout, "/", "/", skip)

	case dir == "in" && src == "-":
		if err := enterRoot(root); err != nil {
			return err
		}
		return extractTar(os.Stdin, filepath.Clean("/"+dst), archive)

	case dir == "in":
		host, err := os.OpenRoot(filepath.Dir(src))
		if err != nil {
			return err
		}
		defer host.Close()
		if err := enterRoot(root); err != nil {
			return err
		}
		dst = filepath.Clean("/" + dst)
		if info, err := os.Stat(dst); err == nil && info.IsDir() {
			dst = filepath.Join(dst, filepath.Base(src))
		}
		return fsutil.CopyBetween(host, filepath.Base(src), fsutil.Host{}, dst, uid, gid)
	}

	resolved, err := fsutil.SecureJoin(root, src)
	if err != nil {
		return err
	}
	src = filepath.Clean("/" + strings.TrimPrefix(resolved, root))
	if dst == "-" {
		if err := enterRoot(root); err != nil {
			return err
		}
		return writeTar(os.Stdout, src, filepath.Dir(src), nil)
	}
	if info, err := os.Stat(dst); err == nil && info.IsDir() {
		dst = filepath.Join(dst, filepath.Base(src))
	} else if info, err := os.Lstat(resolved); err == nil && info.IsDir() {
		os.MkdirAll(filepath.Dir(dst), 0o755)
	}
	if real, err := filepath.EvalSymlinks(dst); err == nil {
		dst = real
	}
	host, err := os.OpenRoot(filepath.Dir(dst))
	if err != nil {
		return err
	}
	defer host.Close()
	if err := enterRoot(root); err != nil {
		return err
	}
	return fsutil.CopyBetween(fsutil.Host{}, src, host, filepath.Base(dst), uid, gid)
}

func copyInChild(args []string) error {
	var stderr bytes.Buffer
	cmd := exec.Command("/proc/self/exe", append([]string{cpCommand}, args...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimPrefix(strings.TrimSpace(stderr.String()), "kaiten: "); msg != "" {
			return errors.New(msg)
		}
		return err
	}
	return nil
}

func enterRoot(root string) error {
	if err := unix.Chroot(root); err != nil {
		return fmt.Errorf("enter the container's root: %w", err)
	}
	return unix.Chdir("/")
}
