// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/nameserver"
)

func StartPasta(pid int, ports []container.Port, fromHost, hostLoopback bool, pidFile string) error {
	args := []string{"--config-net", "--quiet", "--dns-forward", nameserver.Forward, "-T", "none", "-U", "none"}
	if !hostLoopback {
		args = append(args, "--no-map-gw")
	}
	if pidFile != "" {
		os.Remove(pidFile)
		args = append(args, "--pid", pidFile)
	}
	args = append(args, portArgs(ports)...)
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

func portArgs(ports []container.Port) []string {
	var tcp, udp []string
	for _, p := range ports {
		ip := p.HostIP
		if ip == "" {
			ip = "0.0.0.0"
		}
		spec := ip + "/" + strconv.Itoa(p.HostPort) + ":" + strconv.Itoa(p.ContainerPort)
		if p.Proto == "udp" {
			udp = append(udp, "-u", spec)
		} else {
			tcp = append(tcp, "-t", spec)
		}
	}
	if len(tcp) == 0 {
		tcp = []string{"-t", "none"}
	}
	if len(udp) == 0 {
		udp = []string{"-u", "none"}
	}
	return append(tcp, udp...)
}
