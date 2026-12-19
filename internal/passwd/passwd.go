// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package passwd

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type User struct {
	UID, GID uint32
	Groups   []uint32
	Home     string
}

func Lookup(root, spec string) (User, error) {
	pw, _ := os.ReadFile(filepath.Join(root, "etc/passwd"))
	gr, _ := os.ReadFile(filepath.Join(root, "etc/group"))
	return LookupData(pw, gr, spec)
}

func LookupData(passwdFile, groupFile []byte, spec string) (User, error) {
	u := User{Home: "/"}
	if spec == "" {
		spec = "0"
	}
	name, group, hasGroup := strings.Cut(spec, ":")

	users := parse(passwdFile)
	groups := parse(groupFile)

	found := false
	for _, f := range users {
		if len(f) >= 6 && (f[0] == name || f[2] == name) {
			u.UID, u.GID, u.Home, found = num(f[2]), num(f[3]), f[5], true
			name = f[0]
			break
		}
	}
	if !found {
		n, err := strconv.ParseUint(name, 10, 32)
		if err != nil {
			return u, fmt.Errorf("unable to find user %s: no matching entries in passwd file", name)
		}
		u.UID, u.GID = uint32(n), uint32(n)
	}

	if hasGroup {
		gid, err := lookupGroup(groups, group)
		if err != nil {
			return u, err
		}
		u.GID = gid
	}

	u.Groups = []uint32{u.GID}
	for _, f := range groups {
		if len(f) < 4 || num(f[2]) == u.GID {
			continue
		}
		for _, member := range strings.Split(f[3], ",") {
			if member == name {
				u.Groups = append(u.Groups, num(f[2]))
			}
		}
	}
	return u, nil
}

func (u *User) AddGroups(root string, names []string) error {
	if len(names) == 0 {
		return nil
	}
	data, _ := os.ReadFile(filepath.Join(root, "etc/group"))
	groups := parse(data)
	for _, n := range names {
		gid, err := lookupGroup(groups, n)
		if err != nil {
			return err
		}
		u.Groups = append(u.Groups, gid)
	}
	return nil
}

func lookupGroup(groups [][]string, g string) (uint32, error) {
	for _, f := range groups {
		if len(f) >= 3 && (f[0] == g || f[2] == g) {
			return num(f[2]), nil
		}
	}
	n, err := strconv.ParseUint(g, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("unable to find group %s: no matching entries in group file", g)
	}
	return uint32(n), nil
}

func parse(data []byte) [][]string {
	var out [][]string
	s := bufio.NewScanner(bytes.NewReader(data))
	for s.Scan() {
		if line := strings.TrimSpace(s.Text()); line != "" && line[0] != '#' {
			out = append(out, strings.Split(line, ":"))
		}
	}
	return out
}

func num(s string) uint32 {
	n, _ := strconv.ParseUint(s, 10, 32)
	return uint32(n)
}
