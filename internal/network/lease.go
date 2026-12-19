// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package network

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"sort"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/home"
)

const hostsMarker = "# kaiten network "

func update(name string, fn func(*Network) error) error {
	unlock, err := home.Lock("network-" + name)
	if err != nil {
		return err
	}
	defer unlock()
	n, err := Get(name)
	if err != nil {
		return err
	}
	if n.Leases == nil {
		n.Leases = map[string]string{}
	}
	if err := fn(n); err != nil {
		return err
	}
	return home.WriteJSON(path(name), n)
}

func Lease(name, id string) (ip string, err error) {
	return ip, update(name, func(n *Network) error {
		if ip = n.Leases[id]; ip != "" {
			return nil
		}
		used := map[string]bool{}
		for cid, ip := range n.Leases {
			if _, err := container.Load(cid); errors.Is(err, container.ErrNotFound) {
				delete(n.Leases, cid)
				continue
			}
			used[ip] = true
		}
		for h := 2; h < 255; h++ {
			if ip = fmt.Sprintf("10.90.%d.%d", n.Subnet, h); !used[ip] {
				n.Leases[id] = ip
				return nil
			}
		}
		return fmt.Errorf("network %s has no free addresses", name)
	})
}

func Release(name, id string) error {
	if err := update(name, func(n *Network) error { delete(n.Leases, id); return nil }); err != nil {
		return err
	}
	return rewriteHosts(id, name, "")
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

func Holder(ip netip.Addr) *container.Container {
	list, _ := List()
	for _, n := range list {
		for id, leased := range n.Leases {
			if leased != ip.String() {
				continue
			}
			if c, err := container.Load(id); err == nil {
				return c
			}
		}
	}
	return nil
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
			lines = append(lines, ip+"\t"+c.Name+"\n")
		}
	}
	sort.Strings(lines)
	var errs []error
	for id := range members {
		errs = append(errs, rewriteHosts(id, name, strings.Join(lines, "")))
	}
	return errors.Join(errs...)
}

func rewriteHosts(id, name, lines string) error {
	file := container.Dir(id, "hosts")
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	f, err := os.OpenFile(file, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	text := replaceSection(string(data), name, lines)
	_, err = f.WriteString(text)
	return errors.Join(err, f.Truncate(int64(len(text))), f.Close())
}

func replaceSection(hosts, name, lines string) string {
	var out strings.Builder
	inside := false
	for line := range strings.Lines(hosts) {
		if strings.HasPrefix(line, hostsMarker) {
			inside = line == hostsMarker+name+"\n"
		}
		if !inside {
			out.WriteString(line)
		}
	}
	if lines != "" {
		out.WriteString(hostsMarker + name + "\n" + lines)
	}
	return out.String()
}
