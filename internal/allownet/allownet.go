// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package allownet

import (
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var hostname = regexp.MustCompile(`^([a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9_])?)(\.[a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9_])?)*$`)

func Parse(specs []string) ([]string, error) {
	var out []string
	for _, s := range specs {
		name, port, hasPort := strings.Cut(strings.ToLower(s), ":")
		if _, err := netip.ParseAddr(strings.ToLower(s)); err == nil {
			return nil, fmt.Errorf("--allow-net %s: want a name, not an address", s)
		}
		if _, err := netip.ParseAddr(name); err == nil || !hostname.MatchString(name) || len(name) > 253 || name == "localhost" {
			return nil, fmt.Errorf("--allow-net %s: want an exact name such as github.com or db.example.com:5432", s)
		}
		ports := []string{"80", "443"}
		if hasPort {
			n, err := strconv.ParseUint(port, 10, 16)
			if err != nil || n == 0 {
				return nil, fmt.Errorf("--allow-net %s: invalid port %q", s, port)
			}
			ports = []string{strconv.FormatUint(n, 10)}
		}
		for _, p := range ports {
			if target := name + ":" + p; !slices.Contains(out, target) {
				out = append(out, target)
			}
		}
	}
	return out, nil
}

type Host struct {
	Name, IP string
	Ports    []string
}

func Hosts(allowed []string) []Host {
	var out []Host
	for _, a := range allowed {
		name, port, _ := strings.Cut(a, ":")
		i := slices.IndexFunc(out, func(h Host) bool { return h.Name == name })
		if i < 0 {
			i = len(out)
			out = append(out, Host{Name: name, IP: fmt.Sprintf("127.77.%d.%d", i/250, i%250+1)})
		}
		out[i].Ports = append(out[i].Ports, port)
	}
	return out
}

var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("fec0::/10"),
	netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("64:ff9b:1::/48"),
}

var nat64 = netip.MustParsePrefix("64:ff9b::/96")

func public(ip netip.Addr) bool {
	ip = ip.Unmap().WithZone("")
	if nat64.Contains(ip) {
		b := ip.As16()
		ip = netip.AddrFrom4([4]byte(b[12:]))
	}
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || slices.ContainsFunc(reserved, func(p netip.Prefix) bool { return p.Contains(ip) }) {
		return false
	}
	own, err := net.InterfaceAddrs()
	return err == nil && !slices.ContainsFunc(own, func(a net.Addr) bool {
		p, err := netip.ParsePrefix(a.String())
		return err == nil && p.Addr().Unmap() == ip
	})
}
