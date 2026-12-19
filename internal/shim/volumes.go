// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package shim

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/fsutil"
	"golang.org/x/sys/unix"
)

func mountVolumes(rootfs string, mounts []container.Mount) error {
	for _, m := range mounts {
		target, err := fsutil.SecureJoin(rootfs, m.Target)
		if err != nil {
			return err
		}

		switch m.Type {
		case "tmpfs":
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			data := "mode=1777"
			if m.Size > 0 {
				data += ",size=" + strconv.FormatInt(m.Size, 10)
			}
			if err := mountInRoot("tmpfs", rootfs, target, "tmpfs", unix.MS_NOSUID|unix.MS_NODEV, data); err != nil {
				return fmt.Errorf("tmpfs %s: %w", m.Target, err)
			}
			continue

		case "volume":
			if err := container.CheckVolumeName(m.Source); err != nil {
				return err
			}
			src := container.VolumeDir(m.Source)
			if _, err := container.CreateVolume(m.Source, nil); err != nil {
				return err
			}
			if empty(src) {
				fsutil.CopyTree(target, src)
			}
			m.Source = src
		}

		if err := bind(m.Source, rootfs, target, m.ReadOnly); err != nil {
			return fmt.Errorf("mount %s: %w", m.Target, err)
		}
	}
	return nil
}

func bind(src, rootfs, target string, ro bool) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if info.IsDir() {
		err = os.MkdirAll(target, 0o755)
	} else if _, serr := os.Stat(target); serr != nil {
		os.MkdirAll(filepath.Dir(target), 0o755)
		err = os.WriteFile(target, nil, 0o644)
	}
	if err != nil {
		return err
	}

	if err := mountInRoot(src, rootfs, target, "", unix.MS_BIND|unix.MS_REC, ""); err != nil {
		return err
	}
	if ro {
		return remountRO(rootfs, target)
	}
	return nil
}

func mountInRoot(src, rootfs, target, fstype string, flags uintptr, data string) error {
	pinned, done, err := pin(rootfs, target)
	if err != nil {
		return err
	}
	defer done()
	return unix.Mount(src, pinned, fstype, flags, data)
}

func pin(rootfs, target string) (string, func(), error) {
	rel, err := filepath.Rel(rootfs, target)
	if err != nil {
		return "", nil, err
	}
	root, err := unix.Open(rootfs, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return "", nil, err
	}
	defer unix.Close(root)
	fd, err := unix.Openat2(root, rel, &unix.OpenHow{Flags: unix.O_PATH | unix.O_CLOEXEC, Resolve: unix.RESOLVE_IN_ROOT})
	if err != nil {
		return "", nil, err
	}
	return "/proc/self/fd/" + strconv.Itoa(fd), func() { unix.Close(fd) }, nil
}

func remountRO(rootfs, target string) error {
	target, done, err := pin(rootfs, target)
	if err != nil {
		return err
	}
	defer done()
	var st unix.Statfs_t
	if err := unix.Statfs(target, &st); err != nil {
		return err
	}
	flags := uintptr(unix.MS_BIND | unix.MS_REMOUNT | unix.MS_RDONLY)
	for stFlag, msFlag := range map[int64]uintptr{
		unix.ST_NOSUID: unix.MS_NOSUID, unix.ST_NODEV: unix.MS_NODEV, unix.ST_NOEXEC: unix.MS_NOEXEC,
		unix.ST_NOATIME: unix.MS_NOATIME, unix.ST_NODIRATIME: unix.MS_NODIRATIME, unix.ST_RELATIME: unix.MS_RELATIME,
	} {
		if st.Flags&stFlag != 0 {
			flags |= msFlag
		}
	}
	return unix.Mount("", target, "", flags, "")
}

func empty(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) == 0
}
