// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"strconv"
	"strings"
)

func mapIDs(pid int) (full bool, err error) {
	uid, gid := os.Getuid(), os.Getgid()
	p := strconv.Itoa(pid)

	us, uok := subRange("/etc/subuid", uid)
	gs, gok := subRange("/etc/subgid", uid)
	nu, nerr := exec.LookPath("newuidmap")
	ng, gerr := exec.LookPath("newgidmap")

	if uok && gok && nerr == nil && gerr == nil {
		uerr := run(nu, p, "0", strconv.Itoa(uid), "1", "1", us[0], us[1])
		if uerr == nil {
			if err := run(ng, p, "0", strconv.Itoa(gid), "1", "1", gs[0], gs[1]); err != nil {
				return false, err
			}
			return true, nil
		}
	}

	if err := os.WriteFile("/proc/"+p+"/setgroups", []byte("deny"), 0); err != nil {
		return false, err
	}
	if err := os.WriteFile("/proc/"+p+"/uid_map", fmt.Appendf(nil, "0 %d 1", uid), 0); err != nil {
		return false, err
	}
	return false, os.WriteFile("/proc/"+p+"/gid_map", fmt.Appendf(nil, "0 %d 1", gid), 0)
}

func run(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %v: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func subRange(file string, uid int) ([2]string, bool) {
	f, err := os.Open(file)
	if err != nil {
		return [2]string{}, false
	}
	defer f.Close()

	name := strconv.Itoa(uid)
	if u, err := user.LookupId(name); err == nil {
		name = u.Username
	}
	s := bufio.NewScanner(f)
	for s.Scan() {
		parts := strings.Split(strings.TrimSpace(s.Text()), ":")
		if len(parts) == 3 && (parts[0] == name || parts[0] == strconv.Itoa(uid)) {
			return [2]string{parts[1], parts[2]}, true
		}
	}
	return [2]string{}, false
}
