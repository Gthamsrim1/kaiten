// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/container"
)

const DNSForward = "169.254.1.1"

func StartPasta(pid int, ports []container.Port, fromHost bool) error {
	args := []string{"--config-net", "--quiet", "--dns-forward", DNSForward, "-T", "none", "-U", "none"}
	tcp, udp := portSpecs(ports)
	args = append(args, "-t", tcp, "-u", udp)
	if fromHost {
		args = append(args, strconv.Itoa(pid))
	} else {
		args = append(args, "--netns", fmt.Sprintf("/proc/%d/ns/net", pid))
	}

	out, err := exec.Command("pasta", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("pasta: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func portSpecs(ports []container.Port) (tcp, udp string) {
	var t, u []string
	for _, p := range ports {
		spec := strconv.Itoa(p.HostPort) + ":" + strconv.Itoa(p.ContainerPort)
		if p.HostIP != "" {
			spec = p.HostIP + "/" + spec
		}
		if p.Proto == "udp" {
			u = append(u, spec)
		} else {
			t = append(t, spec)
		}
	}
	join := func(s []string) string {
		if len(s) == 0 {
			return "none"
		}
		return strings.Join(s, ",")
	}
	return join(t), join(u)
}
