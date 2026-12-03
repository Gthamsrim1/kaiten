// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package network

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/home"
)

const hostsMarker = "# kaiten network "

func Lease(name, id string) (string, error) {
	unlock, err := home.Lock("network-" + name)
	if err != nil {
		return "", err
	}
	defer unlock()
	n, err := Get(name)
	if err != nil {
		return "", err
	}
	if ip := n.Leases[id]; ip != "" {
		return ip, nil
	}
	used := map[string]bool{}
	for cid, ip := range n.Leases {
		if _, err := container.Load(cid); errors.Is(err, container.ErrNotFound) {
			delete(n.Leases, cid)
			continue
		}
		used[ip] = true
	}
	if n.Leases == nil {
		n.Leases = map[string]string{}
	}
	for h := 2; h < 255; h++ {
		ip := fmt.Sprintf("10.90.%d.%d", n.Subnet, h)
		if !used[ip] {
			n.Leases[id] = ip
			return ip, home.WriteJSON(path(name), n)
		}
	}
	return "", fmt.Errorf("network %s has no free addresses", name)
}

func Members(name string) map[string]string {
	n, err := Get(name)
	if err != nil {
		return nil
	}
	out := map[string]string{}
	for id, ip := range n.Leases {
		if c, err := container.Load(id); err == nil {
			out[c.ID] = ip
		}
	}
	return out
}

func SyncHosts(name string) error {
	unlock, err := home.Lock("network-" + name)
	if err != nil {
		return err
	}
	defer unlock()
	members := Members(name)
	var lines []string
	for id, ip := range members {
		if c, err := container.Load(id); err == nil {
			lines = append(lines, ip+"\t"+c.Name)
		}
	}
	sort.Strings(lines)
	section := hostsMarker + name + "\n" + strings.Join(lines, "\n") + "\n"
	var errs []error
	for id := range members {
		file := container.Dir(id, "hosts")
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		base, _, _ := strings.Cut(string(data), hostsMarker+name+"\n")
		f, err := os.OpenFile(file, os.O_WRONLY|os.O_TRUNC, 0)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		_, err = f.WriteString(base + section)
		errs = append(errs, err, f.Close())
	}
	return errors.Join(errs...)
}
