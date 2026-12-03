// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/container"
)

func exposedOnLoopback(exposed map[string]struct{}) []container.Port {
	specs := make([]string, 0, len(exposed))
	for p := range exposed {
		specs = append(specs, p)
	}
	sort.Strings(specs)
	var out []container.Port
	for _, spec := range specs {
		portS, proto, _ := strings.Cut(spec, "/")
		if proto == "" {
			proto = "tcp"
		}
		port, err := strconv.Atoi(portS)
		if err != nil || port <= 0 || port > 65535 || (proto != "tcp" && proto != "udp") {
			continue
		}
		addr := net.JoinHostPort("127.0.0.1", portS)
		if err := probe(proto, addr); err != nil {
			fmt.Fprintf(os.Stderr, "kaiten: not forwarding exposed port %s from %s (%v); use -p HOSTPORT:%d\n", spec, addr, reason(err), port)
			continue
		}
		out = append(out, container.Port{HostIP: "127.0.0.1", HostPort: port, ContainerPort: port, Proto: proto})
	}
	return out
}

func probe(proto, addr string) error {
	if proto == "udp" {
		c, err := net.ListenPacket("udp", addr)
		if err == nil {
			c.Close()
		}
		return err
	}
	l, err := net.Listen("tcp", addr)
	if err == nil {
		l.Close()
	}
	return err
}

func reason(err error) string {
	switch {
	case strings.Contains(err.Error(), "address already in use"):
		return "already in use"
	case strings.Contains(err.Error(), "permission denied"):
		return "privileged port"
	}
	return err.Error()
}
