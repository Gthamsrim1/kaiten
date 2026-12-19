// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	goruntime "runtime"
	"strings"
)

type Platform struct{ Arch, Variant string }

var (
	part    = regexp.MustCompile(`^[a-z0-9_]+$`)
	aliases = map[string]string{"x86_64": "amd64", "aarch64": "arm64", "i386": "386", "armhf": "arm"}
)

func Parse(s string) (Platform, error) {
	if s == "" || s == "linux" {
		return Platform{Arch: goruntime.GOARCH}, nil
	}
	if strings.Contains(s, ",") {
		return Platform{}, fmt.Errorf("platform %s: build one platform at a time", s)
	}
	parts := strings.Split(strings.ToLower(s), "/")
	if parts[0] == "linux" {
		parts = parts[1:]
	} else if len(parts) > 1 {
		return Platform{}, fmt.Errorf("platform %s: only linux is supported", s)
	}
	for _, p := range parts {
		if len(parts) > 2 || !part.MatchString(p) {
			return Platform{}, fmt.Errorf("invalid platform %q: want linux/ARCH or linux/ARCH/VARIANT", s)
		}
	}
	p := Platform{Arch: parts[0]}
	if a := aliases[p.Arch]; a != "" {
		p.Arch = a
	}
	if len(parts) == 2 && !(p.Arch == "arm64" && parts[1] == "v8") {
		p.Variant = parts[1]
	}
	return p, nil
}

func (p Platform) Native() bool { return p.Arch == goruntime.GOARCH && p.Variant == "" }

func (p Platform) String() string { return strings.TrimSuffix("linux/"+p.Arch+"/"+p.Variant, "/") }

var machines = map[string]string{"amd64": "3e00", "386": "0300", "arm64": "b700", "arm": "2800", "riscv64": "f300",
	"ppc64le": "1500", "s390x": "0016", "loong64": "0201", "mips64le": "0800"}

func Runnable(arch string) error { return runnable(arch, "/proc/sys/fs/binfmt_misc") }

func runnable(arch, dir string) error {
	host := goruntime.GOARCH
	if arch == "" || arch == host || host == "amd64" && arch == "386" || host == "arm64" && arch == "arm" {
		return nil
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	outside := false
	for _, f := range files {
		data, _ := os.ReadFile(f)
		text := string(data)
		_, magic, _ := strings.Cut(text, "\nmagic ")
		if !strings.HasPrefix(text, "enabled\n") || !strings.HasPrefix(magic, "7f454c46") || len(magic) < 40 || magic[36:40] != machines[arch] {
			continue
		}
		_, flags, _ := strings.Cut(text, "\nflags: ")
		flags, _, _ = strings.Cut(flags, "\n")
		if strings.Contains(flags, "F") {
			return nil
		}
		outside = true
	}
	if outside {
		return fmt.Errorf("the emulator for linux/%s is registered without the F flag, so containers cannot use it: install qemu-user-binfmt (qemu-user-static on older systems)", arch)
	}
	return fmt.Errorf("this computer cannot run linux/%s programs: install QEMU (package qemu-user-binfmt, or qemu-user-static on older systems)", arch)
}
