// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package container

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

type Device struct {
	Host     string
	Path     string
	ReadOnly bool `json:",omitempty"`
}

type Ulimit struct {
	Name string
	Soft int64
	Hard int64
}

func ParseDevices(specs []string, gpus string) ([]Device, error) {
	switch gpus {
	case "":
	case "all":
		for _, pattern := range []string{"/dev/nvidia*", "/dev/dri", "/dev/kfd"} {
			m, _ := filepath.Glob(pattern)
			specs = append(specs, m...)
		}
	default:
		return nil, fmt.Errorf("--gpus %q: only 'all' is supported", gpus)
	}
	var out []Device
	for _, s := range specs {
		parts := strings.Split(s, ":")
		d := Device{Host: parts[0], Path: parts[0]}
		perms := "rwm"
		switch {
		case len(parts) == 2 && strings.HasPrefix(parts[1], "/"):
			d.Path = parts[1]
		case len(parts) == 2:
			perms = parts[1]
		case len(parts) == 3:
			d.Path, perms = parts[1], parts[2]
		case len(parts) > 3:
			return nil, fmt.Errorf("invalid device %q (want HOST[:CONTAINER][:PERMS])", s)
		}
		if strings.Trim(perms, "rwm") != "" || !strings.HasPrefix(d.Host, "/dev/") || !filepath.IsAbs(d.Path) {
			return nil, fmt.Errorf("invalid device %q (want /dev/HOST[:/dev/CONTAINER][:rwm])", s)
		}
		d.ReadOnly = !strings.Contains(perms, "w")
		out = append(out, d)
	}
	return out, nil
}

var rlimits = map[string]int{
	"as": unix.RLIMIT_AS, "core": unix.RLIMIT_CORE, "cpu": unix.RLIMIT_CPU, "data": unix.RLIMIT_DATA,
	"fsize": unix.RLIMIT_FSIZE, "locks": unix.RLIMIT_LOCKS, "memlock": unix.RLIMIT_MEMLOCK,
	"msgqueue": unix.RLIMIT_MSGQUEUE, "nice": unix.RLIMIT_NICE, "nofile": unix.RLIMIT_NOFILE,
	"nproc": unix.RLIMIT_NPROC, "rss": unix.RLIMIT_RSS, "rtprio": unix.RLIMIT_RTPRIO,
	"rttime": unix.RLIMIT_RTTIME, "sigpending": unix.RLIMIT_SIGPENDING, "stack": unix.RLIMIT_STACK,
}

func RlimitResource(name string) (int, bool) { r, ok := rlimits[name]; return r, ok }

func ParseUlimits(specs []string) ([]Ulimit, error) {
	var out []Ulimit
	for _, s := range specs {
		name, val, ok := strings.Cut(s, "=")
		if _, known := rlimits[name]; !ok || !known {
			return nil, fmt.Errorf("invalid ulimit %q (want NAME=SOFT[:HARD], e.g. nofile=1024:2048)", s)
		}
		softS, hardS, hasHard := strings.Cut(val, ":")
		soft, err := strconv.ParseInt(softS, 10, 64)
		hard := soft
		if err == nil && hasHard {
			hard, err = strconv.ParseInt(hardS, 10, 64)
		}
		if err != nil || soft < -1 || hard < -1 || (hard != -1 && (soft == -1 || soft > hard)) {
			return nil, fmt.Errorf("invalid ulimit %q: soft must not exceed hard", s)
		}
		out = append(out, Ulimit{Name: name, Soft: soft, Hard: hard})
	}
	return out, nil
}

func mountOptions(spec, opts string) (readOnly bool, err error) {
	for _, o := range strings.Split(opts, ",") {
		switch o {
		case "ro", "readonly":
			readOnly = true
		case "rw", "z", "Z", "nocopy", "consistent", "cached", "delegated",
			"private", "rprivate", "shared", "rshared", "slave", "rslave":
		default:
			return false, fmt.Errorf("invalid volume %q: unknown option %q", spec, o)
		}
	}
	return readOnly, nil
}

func CheckRestart(policy string) error {
	name, limit, limited := strings.Cut(policy, ":")
	switch {
	case !limited && (name == "" || name == "no" || name == "always" || name == "unless-stopped" || name == "on-failure"):
		return nil
	case limited && name == "on-failure":
		if n, err := strconv.Atoi(limit); err == nil && n >= 0 {
			return nil
		}
	}
	return fmt.Errorf("invalid restart policy %q (want no, always, unless-stopped or on-failure[:N])", policy)
}

func (c Config) RestartsAtBoot() bool { return c.Restart == "always" || c.Restart == "unless-stopped" }

func (c Config) WantsHostGateway() bool {
	return slices.ContainsFunc(c.ExtraHosts, func(h string) bool { return strings.HasSuffix(h, ":host-gateway") })
}

func (c Config) OwnNetwork() bool {
	return c.Network != "host" && c.Network != "pod" && !strings.HasPrefix(c.Network, "container:")
}
