// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package seccomp

//go:generate go run mktables.go

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

//go:embed default.json
var defaultJSON []byte

type Profile struct {
	DefaultAction   string  `json:"defaultAction"`
	DefaultErrnoRet *uint32 `json:"defaultErrnoRet"`
	Syscalls        []Rule  `json:"syscalls"`
}

type Rule struct {
	Name     string   `json:"name"`
	Names    []string `json:"names"`
	Action   string   `json:"action"`
	ErrnoRet *uint32  `json:"errnoRet"`
	Args     []Arg    `json:"args"`
	Includes Filter   `json:"includes"`
	Excludes Filter   `json:"excludes"`
}

type Filter struct {
	Caps      []string `json:"caps"`
	Arches    []string `json:"arches"`
	MinKernel string   `json:"minKernel"`
}

type Arg struct {
	Index    uint   `json:"index"`
	Value    uint64 `json:"value"`
	ValueTwo uint64 `json:"valueTwo"`
	Op       string `json:"op"`
}

func Parse(data []byte) (*Profile, error) {
	if len(data) == 0 {
		data = defaultJSON
	}
	var p Profile
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("seccomp profile: %w", err)
	}
	return &p, nil
}

func action(name string, errno *uint32) (uint32, error) {
	switch name {
	case "SCMP_ACT_ALLOW":
		return unix.SECCOMP_RET_ALLOW, nil
	case "SCMP_ACT_ERRNO":
		e := uint32(unix.EPERM)
		if errno != nil {
			e = *errno
		}
		return unix.SECCOMP_RET_ERRNO | e&unix.SECCOMP_RET_DATA, nil
	case "SCMP_ACT_KILL", "SCMP_ACT_KILL_THREAD":
		return unix.SECCOMP_RET_KILL_THREAD, nil
	case "SCMP_ACT_KILL_PROCESS":
		return unix.SECCOMP_RET_KILL_PROCESS, nil
	case "SCMP_ACT_TRAP":
		return unix.SECCOMP_RET_TRAP, nil
	case "SCMP_ACT_LOG":
		return unix.SECCOMP_RET_LOG, nil
	}
	return 0, fmt.Errorf("seccomp action %q is not supported", name)
}

func (r Rule) applies(arch string, caps map[string]bool, kernel [2]int) bool {
	for _, c := range r.Includes.Caps {
		if !caps[capName(c)] {
			return false
		}
	}
	for _, c := range r.Excludes.Caps {
		if caps[capName(c)] {
			return false
		}
	}
	if len(r.Includes.Arches) > 0 && !slices.Contains(r.Includes.Arches, arch) {
		return false
	}
	if slices.Contains(r.Excludes.Arches, arch) {
		return false
	}
	if v := r.Includes.MinKernel; v != "" {
		if min := version(v); kernel[0] < min[0] || kernel[0] == min[0] && kernel[1] < min[1] {
			return false
		}
	}
	return true
}

func capName(c string) string { return strings.TrimPrefix(strings.ToUpper(c), "CAP_") }

func version(s string) [2]int {
	var v [2]int
	fmt.Sscanf(s, "%d.%d", &v[0], &v[1])
	return v
}
