// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"bytes"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/network"
)

func AttachNetworks(c *container.Container, pid int) error {
	if len(c.Config.Networks) == 0 {
		return nil
	}
	p, err := LoadPod(c.Config.Pod)
	if err != nil {
		return err
	}
	var host, guest strings.Builder
	var joined []string
	for i, n := range c.Config.Networks {
		if n.Address == "" {
			ip, err := network.Lease(n.Network, c.ID)
			if err != nil {
				return err
			}
			n.Address = ip + "/24"
			joined = append(joined, n.Network)
		}
		ipBatch(p.Pid, "link add "+n.Bridge+" type bridge\n", true)
		peer, inner := fmt.Sprintf("v%s%d", c.ID[:8], i), "knet"+strconv.Itoa(i)
		fmt.Fprintf(&host, "link set %s up\nlink add %s type veth peer name %s netns %d\nlink set %s master %s up\n",
			n.Bridge, peer, inner, pid, peer, n.Bridge)
		fmt.Fprintf(&guest, "addr add %s dev %s\nlink set %s up\n", n.Address, inner, inner)
	}
	if err := ipBatch(p.Pid, host.String(), false); err != nil {
		return fmt.Errorf("connect to networks: %w", err)
	}
	if err := ipBatch(pid, guest.String(), false); err != nil {
		return fmt.Errorf("configure network addresses: %w", err)
	}
	for _, n := range joined {
		network.SyncHosts(n)
	}
	return nil
}

func ipBatch(pid int, cmds string, ignoreErrors bool) error {
	cmd := exec.Command("nsenter", "--target", strconv.Itoa(pid), "--net", "--", "ip", "-batch", "-")
	cmd.Stdin = strings.NewReader(cmds)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil && !ignoreErrors {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(out.String()))
	}
	return nil
}
