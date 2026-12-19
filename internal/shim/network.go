// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package shim

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/allownet"
	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/fsutil"
	"github.com/Gthamsrim1/kaiten/internal/nameserver"
	"github.com/Gthamsrim1/kaiten/internal/network"
)

func writeEtcFiles(c *container.Container, rootfs string) error {
	ip := "127.0.1.1"
	switch c.Config.Network {
	case "pasta":
		ip = hostIP()
	case "pod":
		ip = "127.0.0.1"
	}
	if strings.HasPrefix(c.Config.Network, "container:") {
		ip = "127.0.0.1"
	}
	hosts := "127.0.0.1\tlocalhost\n::1\tlocalhost ip6-localhost ip6-loopback\n" + ip + "\t" + c.Config.Hostname + "\n"
	for _, h := range allownet.Hosts(c.Config.AllowNet) {
		hosts += h.IP + "\t" + h.Name + "\n"
	}
	for _, h := range c.Config.ExtraHosts {
		if name, addr, ok := strings.Cut(h, ":"); ok {
			if addr == "host-gateway" {
				addr = hostGateway(c.Config.Network)
			}
			hosts += addr + "\t" + name + "\n"
		}
	}

	files := map[string]string{
		"hosts":       hosts,
		"hostname":    c.Config.Hostname + "\n",
		"resolv.conf": resolvConf(c, "/etc/resolv.conf"),
	}
	etc, err := fsutil.SecureJoin(rootfs, "etc")
	if err != nil {
		return err
	}
	for name, content := range files {
		src := container.Dir(c.ID, name)
		if err := os.WriteFile(src, []byte(content), 0o644); err != nil {
			return err
		}
		target := filepath.Join(etc, name)
		if info, err := os.Lstat(target); err == nil && info.Mode()&os.ModeSymlink != 0 {
			os.Remove(target)
		}
		if err := bind(src, rootfs, target, false); err != nil && !c.Config.ReadOnly {
			return fmt.Errorf("/etc/%s: %w", name, err)
		}
	}
	return nil
}

func WriteResolvConf(c *container.Container) error {
	return os.WriteFile(container.Dir(c.ID, "resolv.conf"), []byte(resolvConf(c, "/etc/resolv.conf")), 0o644)
}

func resolvConf(c *container.Container, hostFile string) string {
	data, _ := os.ReadFile(hostFile)
	var servers []string
	var b strings.Builder
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSpace(line)
		if addr, ok := strings.CutPrefix(line, "nameserver"); ok && c.Config.Network == "host" {
			servers = append(servers, strings.TrimSpace(addr))
		} else if strings.HasPrefix(line, "search") || strings.HasPrefix(line, "options") {
			b.WriteString(line + "\n")
		}
	}
	if len(servers) == 0 || len(c.Config.DNS) > 0 {
		servers = nameserver.Upstream(c.Config.DNS, hostFile)
	}
	if network.Joined(c) && len(c.Config.Networks) > 0 {
		if n, err := network.Get(c.Config.Networks[0].Network); err == nil {
			servers = []string{n.Gateway()}
		}
	}
	var out strings.Builder
	for i, s := range servers {
		if !slices.Contains(servers[:i], s) {
			out.WriteString("nameserver " + s + "\n")
		}
	}
	return out.String() + b.String()
}

func hostIP() string {
	conn, err := net.Dial("udp", "192.0.2.1:9")
	if err != nil {
		return "127.0.1.1"
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP.String()
}

func hostGateway(network string) string {
	if network == "host" {
		return "127.0.0.1"
	}
	data, _ := os.ReadFile("/proc/net/route")
	for _, line := range strings.Split(string(data), "\n")[1:] {
		f := strings.Fields(line)
		if len(f) > 2 && f[1] == "00000000" && len(f[2]) == 8 {
			var b [4]byte
			if _, err := fmt.Sscanf(f[2], "%02x%02x%02x%02x", &b[3], &b[2], &b[1], &b[0]); err == nil {
				return net.IP(b[:]).String()
			}
		}
	}
	return "127.0.0.1"
}

func resolveThroughPasta() {
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, net.JoinHostPort(nameserver.Forward, "53"))
	}}
}
