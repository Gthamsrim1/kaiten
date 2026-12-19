// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pid1

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

var (
	maskedPaths = []string{
		"/proc/asound", "/proc/acpi", "/proc/interrupts", "/proc/kcore", "/proc/keys", "/proc/latency_stats",
		"/proc/timer_list", "/proc/timer_stats", "/proc/sched_debug", "/proc/scsi",
		"/sys/firmware", "/sys/devices/virtual/powercap",
	}
	readonlyPaths = []string{"/proc/bus", "/proc/fs", "/proc/irq", "/proc/sys", "/proc/sysrq-trigger"}
)

func mountKernelFS(rootfs string, ownNet, privileged bool, sysctls map[string]string) error {
	proc := filepath.Join(rootfs, "proc")
	os.MkdirAll(proc, 0o555)
	if err := unix.Mount("proc", proc, "proc", unix.MS_NOSUID|unix.MS_NODEV|unix.MS_NOEXEC, ""); err != nil {
		return fmt.Errorf("mount /proc: %w", err)
	}
	for name, value := range sysctls {
		if err := os.WriteFile(filepath.Join(proc, "sys", strings.ReplaceAll(name, ".", "/")), []byte(value), 0); err != nil {
			return fmt.Errorf("sysctl %s=%s: %w", name, value, err)
		}
	}

	sys := filepath.Join(rootfs, "sys")
	os.MkdirAll(sys, 0o555)
	sysFlags := uintptr(unix.MS_NOSUID | unix.MS_NODEV | unix.MS_NOEXEC | unix.MS_RDONLY)
	if !ownNet || unix.Mount("sysfs", sys, "sysfs", sysFlags, "") != nil {
		if err := unix.Mount("/sys", sys, "", unix.MS_BIND|unix.MS_REC, ""); err != nil {
			return fmt.Errorf("mount /sys: %w", err)
		}
		if !privileged {
			unix.MountSetattr(unix.AT_FDCWD, sys, unix.AT_RECURSIVE, &unix.MountAttr{Attr_set: unix.MOUNT_ATTR_RDONLY})
		}
	}
	unix.Mount("cgroup2", filepath.Join(sys, "fs/cgroup"), "cgroup2", sysFlags, "")
	unix.Mount("mqueue", filepath.Join(rootfs, "dev/mqueue"), "mqueue", unix.MS_NOSUID|unix.MS_NODEV|unix.MS_NOEXEC, "")

	if privileged {
		return nil
	}
	for _, p := range maskedPaths {
		mask(filepath.Join(rootfs, p), rootfs)
	}
	for _, p := range readonlyPaths {
		p = filepath.Join(rootfs, p)
		if unix.Mount(p, p, "", unix.MS_BIND|unix.MS_REC, "") == nil {
			unix.Mount("", p, "", unix.MS_BIND|unix.MS_REMOUNT|unix.MS_RDONLY|unix.MS_NOSUID|unix.MS_NODEV|unix.MS_NOEXEC, "")
		}
	}
	return nil
}

func mask(p, rootfs string) {
	info, err := os.Stat(p)
	if err != nil {
		return
	}
	if info.IsDir() {
		unix.Mount("tmpfs", p, "tmpfs", unix.MS_RDONLY, "size=0")
		return
	}
	unix.Mount(filepath.Join(rootfs, "dev/null"), p, "", unix.MS_BIND, "")
}

func pivot(rootfs string, readOnly bool) error {
	if readOnly {
		if err := unix.Mount("", rootfs, "", unix.MS_BIND|unix.MS_REMOUNT|unix.MS_RDONLY, ""); err != nil {
			return fmt.Errorf("read-only root: %w", err)
		}
	}
	if err := unix.Chdir(rootfs); err != nil {
		return err
	}
	if err := unix.PivotRoot(".", "."); err != nil {
		return fmt.Errorf("pivot_root: %w", err)
	}
	if err := unix.Unmount(".", unix.MNT_DETACH); err != nil {
		return fmt.Errorf("detach old root: %w", err)
	}
	return unix.Chdir("/")
}
