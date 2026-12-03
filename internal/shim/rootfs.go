// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package shim

import (
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
	"runtime/debug"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/rofs"
	"golang.org/x/sys/unix"
)

func MountRootfs(c *container.Container, full bool) (string, error) { return mountRootfs(c, full) }

func mountRootfs(c *container.Container, full bool) (string, error) {
	if err := unix.Mount("", "/", "", unix.MS_REC|unix.MS_PRIVATE, ""); err != nil {
		return "", fmt.Errorf("make mounts private: %w", err)
	}

	img, err := image.Get(c.Config.ImageID)
	if err != nil {
		return "", err
	}
	tree, err := image.Tree(img)
	if err != nil {
		return "", err
	}
	st, err := image.Objects()
	if err != nil {
		return "", err
	}

	lower := container.Dir(c.ID, "lower")
	if _, err := rofs.Mount(lower, tree, st, rofs.Options{Squash: !full}); err != nil {
		return "", fmt.Errorf("mount image: %w", err)
	}
	go st.TrimWhenIdle(5*time.Second, func() {
		goruntime.GC()
		debug.FreeOSMemory()
	})

	rootfs := container.Dir(c.ID, "rootfs")
	opts := fmt.Sprintf("lowerdir=%s,upperdir=%s,workdir=%s,userxattr", lower, container.Dir(c.ID, "upper"), container.Dir(c.ID, "work"))
	if err := unix.Mount("overlay", rootfs, "overlay", 0, opts); err != nil {
		return "", fmt.Errorf("mount overlay: %w", err)
	}
	return rootfs, nil
}

var hostDevices = []string{"null", "zero", "full", "random", "urandom", "tty"}

func mountDev(rootfs string, full bool) error {
	dev := filepath.Join(rootfs, "dev")
	if err := os.MkdirAll(dev, 0o755); err != nil {
		return err
	}
	if err := unix.Mount("tmpfs", dev, "tmpfs", unix.MS_NOSUID|unix.MS_STRICTATIME, "mode=755,size=65536k"); err != nil {
		return fmt.Errorf("mount /dev: %w", err)
	}
	for _, d := range hostDevices {
		p := filepath.Join(dev, d)
		if err := os.WriteFile(p, nil, 0o666); err != nil {
			return err
		}
		if err := unix.Mount("/dev/"+d, p, "", unix.MS_BIND, ""); err != nil {
			return fmt.Errorf("bind /dev/%s: %w", d, err)
		}
	}

	ptsOpts := "newinstance,ptmxmode=0666,mode=0620"
	if full {
		ptsOpts += ",gid=5"
	}
	for _, m := range []struct{ dir, fs, opts string }{
		{"pts", "devpts", ptsOpts},
		{"shm", "tmpfs", "mode=1777,size=65536k"},
	} {
		p := filepath.Join(dev, m.dir)
		os.MkdirAll(p, 0o755)
		if err := unix.Mount(m.fs, p, m.fs, unix.MS_NOSUID|unix.MS_NOEXEC, m.opts); err != nil {
			return fmt.Errorf("mount /dev/%s: %w", m.dir, err)
		}
	}
	os.MkdirAll(filepath.Join(dev, "mqueue"), 0o755)

	for name, target := range map[string]string{
		"ptmx": "pts/ptmx", "fd": "/proc/self/fd", "stdin": "/proc/self/fd/0",
		"stdout": "/proc/self/fd/1", "stderr": "/proc/self/fd/2", "core": "/proc/kcore",
	} {
		if err := os.Symlink(target, filepath.Join(dev, name)); err != nil {
			return err
		}
	}
	return nil
}

func mountDevices(rootfs string, devices []container.Device) error {
	for _, d := range devices {
		info, err := os.Stat(d.Host)
		if err != nil {
			return fmt.Errorf("device %s: %w", d.Host, err)
		}
		target := filepath.Join(rootfs, filepath.Clean("/"+d.Path))
		if info.IsDir() {
			err = os.MkdirAll(target, 0o755)
		} else if err = os.MkdirAll(filepath.Dir(target), 0o755); err == nil {
			err = os.WriteFile(target, nil, 0o666)
		}
		if err != nil {
			return fmt.Errorf("device %s: %w", d.Path, err)
		}
		if err := unix.Mount(d.Host, target, "", unix.MS_BIND|unix.MS_REC, ""); err != nil {
			return fmt.Errorf("device %s: %w", d.Host, err)
		}
		if d.ReadOnly {
			unix.Mount("", target, "", unix.MS_BIND|unix.MS_REMOUNT|unix.MS_RDONLY, "")
		}
	}
	return nil
}
