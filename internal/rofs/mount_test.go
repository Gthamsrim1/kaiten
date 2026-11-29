// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package rofs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/nstest"
	"golang.org/x/sys/unix"
)

func TestOverlayOnFUSE(t *testing.T) {
	src, _ := filepath.Abs("../../rootfs")
	if _, err := os.Stat(filepath.Join(src, "bin/busybox")); err != nil {
		t.Skip("no rootfs/ with busybox in the repository")
	}
	if !nstest.Inside(t, false) {
		return
	}

	dir := t.TempDir()
	st, _ := cas.Open(filepath.Join(dir, "objects"))
	entries, err := layer.FromDir(src, st)
	if err != nil {
		t.Fatal(err)
	}

	lower, upper, work, root := filepath.Join(dir, "l"), filepath.Join(dir, "u"), filepath.Join(dir, "w"), filepath.Join(dir, "r")
	for _, d := range []string{lower, upper, work, root} {
		os.Mkdir(d, 0o755)
	}

	srv, err := Mount(lower, layer.Merge(entries), st, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Unmount()

	opts := "lowerdir=" + lower + ",upperdir=" + upper + ",workdir=" + work + ",userxattr"
	if err := unix.Mount("overlay", root, "overlay", 0, opts); err != nil {
		t.Fatal("overlay on fuse: ", err)
	}
	defer unix.Unmount(root, unix.MNT_DETACH)

	out, err := exec.Command("chroot", root, "/bin/sh", "-c", "echo hi > /etc/new; cat /etc/alpine-release /etc/new; rm /etc/motd; test ! -e /etc/motd && echo removed").CombinedOutput()
	t.Logf("%s", out)
	if err != nil || !strings.Contains(string(out), "hi") || !strings.Contains(string(out), "removed") {
		t.Fatalf("container shell failed: %v", err)
	}
}
