// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package container

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

func ParseMount(spec string) (Mount, error) {
	m := Mount{Type: "volume"}
	for _, opt := range strings.Split(spec, ",") {
		key, val, hasVal := strings.Cut(opt, "=")
		switch key {
		case "type":
			m.Type = val
		case "source", "src":
			m.Source = val
		case "target", "dst", "destination":
			m.Target = val
		case "readonly", "ro":
			if hasVal && val != "true" && val != "1" && val != "false" && val != "0" {
				return m, fmt.Errorf("--mount %s: %s must be true or false", spec, key)
			}
			m.ReadOnly = !hasVal || val == "true" || val == "1"
		case "tmpfs-size":
			size, err := ParseBytes(val)
			if err != nil || size <= 0 {
				return m, fmt.Errorf("--mount %s: invalid tmpfs-size", spec)
			}
			m.Size = size
		default:
			return m, fmt.Errorf("--mount %s: unknown option %q (use type, source, target, readonly, tmpfs-size)", spec, key)
		}
	}
	if !filepath.IsAbs(m.Target) {
		return m, fmt.Errorf("--mount %s: target must be an absolute path", spec)
	}
	if m.Size > 0 && m.Type != "tmpfs" {
		return m, fmt.Errorf("--mount %s: tmpfs-size needs type=tmpfs", spec)
	}
	switch m.Type {
	case "bind":
		if m.Source == "" {
			return m, fmt.Errorf("--mount %s: a bind mount needs a source", spec)
		}
		abs, err := filepath.Abs(m.Source)
		if err != nil {
			return m, err
		}
		if _, err := os.Stat(abs); err != nil {
			return m, fmt.Errorf("--mount %s: %w", spec, err)
		}
		m.Source = abs
	case "volume":
		if err := CheckVolumeName(m.Source); err != nil {
			return m, err
		}
	case "tmpfs":
		if m.Source != "" || m.ReadOnly {
			return m, fmt.Errorf("--mount %s: a tmpfs takes no source and cannot be read-only", spec)
		}
	default:
		return m, fmt.Errorf("--mount %s: type must be bind, volume or tmpfs", spec)
	}
	return m, nil
}

var (
	sysctlName = regexp.MustCompile(`^[a-z0-9_-]+(\.[A-Za-z0-9_-]+)+$`)
	ipcSysctls = []string{"kernel.msgmax", "kernel.msgmnb", "kernel.msgmni", "kernel.sem", "kernel.shmall",
		"kernel.shmmax", "kernel.shmmni", "kernel.shm_rmid_forced"}
)

func CheckSysctls(set map[string]string, network string) error {
	for name := range set {
		isNet := strings.HasPrefix(name, "net.")
		if !sysctlName.MatchString(name) || !isNet && !strings.HasPrefix(name, "fs.mqueue.") && !slices.Contains(ipcSysctls, name) {
			return fmt.Errorf("sysctl %s cannot be set for one container: it is not net.*, fs.mqueue.* or a kernel.shm*, kernel.msg* or kernel.sem setting", name)
		}
		if isNet && (network == "host" || strings.HasPrefix(network, "container:")) {
			return fmt.Errorf("sysctl %s needs a network of its own, not --network %s", name, network)
		}
	}
	return nil
}
