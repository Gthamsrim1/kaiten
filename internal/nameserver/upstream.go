// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package nameserver

import (
	"net"
	"os"
	"slices"
	"strings"
)

const Forward = "169.254.1.1"

func Upstream(custom []string, hostFile string) []string {
	if len(custom) > 0 {
		return custom
	}
	var out []string
	data, _ := os.ReadFile(hostFile)
	for line := range strings.Lines(string(data)) {
		f := strings.Fields(line)
		if len(f) < 2 || f[0] != "nameserver" {
			continue
		}
		addr := f[1]
		if net.ParseIP(addr).IsLoopback() {
			addr = Forward
		}
		if !slices.Contains(out, addr) {
			out = append(out, addr)
		}
	}
	if len(out) == 0 {
		return []string{"8.8.8.8", "1.1.1.1"}
	}
	return out
}
