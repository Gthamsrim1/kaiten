// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"bytes"
	"errors"
	"fmt"
	"net/netip"
	"os"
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
	for _, n := range c.Config.Networks {
		if err := attach(c, p.Pid, pid, n); err != nil {
			return err
		}
	}
	return nil
}

func attach(c *container.Container, pod, pid int, n container.Attachment) error {
	leased := n.Address == ""
	var gateway string
	if leased {
		ip, err := network.Lease(n.Network, c.ID)
		if err != nil {
			return err
		}
		net, err := network.Get(n.Network)
		if err != nil {
			return err
		}
		n.Address, n.Bridge = ip+"/24", net.Bridge()
		gateway = fmt.Sprintf("link set %s address %s\naddr add %s/24 dev %s\n", n.Bridge, hardwareAddress(net.Gateway()), net.Gateway(), n.Bridge)
	}
	outer, inner := linkNames(c, n.Bridge)
	ipBatch(pod, "link del "+outer+"\nlink add "+n.Bridge+" type bridge\n"+gateway, true)
	if err := ipBatch(pod, fmt.Sprintf("link set %s up\nlink add %s type veth peer name %s netns %d\nlink set %s master %s up\n",
		n.Bridge, outer, inner, pid, outer, n.Bridge), false); err != nil {
		return fmt.Errorf("connect to network %s: %w", n.Network, err)
	}
	if err := ipBatch(pid, fmt.Sprintf("link set %s address %s\naddr add %s dev %s\nlink set %s up\n", inner, hardwareAddress(strings.TrimSuffix(n.Address, "/24")), n.Address, inner, inner), false); err != nil {
		return fmt.Errorf("configure the address on network %s: %w", n.Network, err)
	}
	if leased {
		return network.SyncHosts(n.Network)
	}
	return nil
}

func linkNames(c *container.Container, bridge string) (outer, inner string) {
	n := strings.TrimPrefix(bridge, "kb")
	return "v" + c.ID[:8] + "n" + n, "knet" + n
}

func hardwareAddress(addr string) string {
	ip := netip.MustParseAddr(addr).As4()
	return fmt.Sprintf("02:42:%02x:%02x:%02x:%02x", ip[0], ip[1], ip[2], ip[3])
}

func ipBatch(pid int, cmds string, ignoreErrors bool) error {
	args := []string{"--target", strconv.Itoa(pid), "--net"}
	if userNS(pid) != userNS(os.Getpid()) {
		args = append(args, "--user", "--preserve-credentials")
	}
	args = append(args, "--", "ip")
	if ignoreErrors {
		args = append(args, "-force")
	}
	cmd := exec.Command("nsenter", append(args, "-batch", "-")...)
	cmd.Stdin = strings.NewReader(cmds)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil && !ignoreErrors {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(out.String()))
	}
	return nil
}

func userNS(pid int) string {
	ns, _ := os.Readlink(fmt.Sprintf("/proc/%d/ns/user", pid))
	return ns
}

func networkPod(c *container.Container) (live bool, pod int, err error) {
	live = running(c) == nil
	if !live || c.State.Pid == 0 {
		return live, 0, nil
	}
	p, err := LoadPod(network.Pod)
	if err != nil || userNS(p.Pid) != userNS(c.State.Pid) {
		return live, 0, fmt.Errorf("container %s did not start on a kaiten network, so its networks cannot change while it runs: stop it first (kaiten stop %s)", c.Name, c.Name)
	}
	return live, p.Pid, nil
}

func Connect(id, name string) (c *container.Container, err error) {
	return c, container.WithLock(func() error {
		if c, err = container.Load(id); err != nil {
			return err
		}
		if _, err := network.Get(name); err != nil {
			return err
		}
		for _, n := range c.Config.Networks {
			if n.Network == name {
				return fmt.Errorf("container %s is already on network %s", c.Name, name)
			}
		}
		switch {
		case len(c.Config.AllowNet) > 0:
			return fmt.Errorf("container %s runs with --allow-net and can join no other network", c.Name)
		case c.Config.Pod != "" && !network.Joined(c):
			return fmt.Errorf("container %s belongs to a project: set networks in its file", c.Name)
		case c.Config.Network != "pasta":
			return fmt.Errorf("container %s runs with --network %s and can join no other network", c.Name, c.Config.Network)
		}
		_, pod, err := networkPod(c)
		if err != nil {
			return err
		}
		n := container.Attachment{Network: name}
		c.Config.Pod, c.Config.Networks = network.Pod, append(c.Config.Networks, n)
		if err := container.Save(c); err != nil || pod == 0 {
			return err
		}
		if err := attach(c, pod, c.State.Pid, n); err != nil {
			c.Config.Networks = c.Config.Networks[:len(c.Config.Networks)-1]
			return errors.Join(err, container.Save(c), network.Release(name, c.ID))
		}
		return nil
	})
}

func Disconnect(id, name string) (c *container.Container, err error) {
	return c, container.WithLock(func() error {
		if c, err = container.Load(id); err != nil {
			return err
		}
		at := -1
		for i, n := range c.Config.Networks {
			if n.Network == name && network.Joined(c) {
				at = i
			}
		}
		if at < 0 {
			return fmt.Errorf("container %s is not on network %s", c.Name, name)
		}
		n, err := network.Get(name)
		if err != nil {
			return err
		}
		_, pod, err := networkPod(c)
		if err != nil {
			return err
		}
		if pod != 0 {
			outer, _ := linkNames(c, n.Bridge())
			if err := ipBatch(pod, "link del "+outer+"\n", false); err != nil {
				return fmt.Errorf("leave network %s: %w", name, err)
			}
		}
		c.Config.Networks = append(c.Config.Networks[:at], c.Config.Networks[at+1:]...)
		return errors.Join(container.Save(c), network.Release(name, c.ID), network.SyncHosts(name))
	})
}

func RemoveNetwork(name string) error {
	n, err := network.Get(name)
	if err != nil {
		return err
	}
	if err := network.Remove(name); err != nil {
		return err
	}
	RemovePod(network.LegacyPod(name))
	if left, _ := network.List(); len(left) == 0 {
		RemovePod(network.Pod)
	} else if p, err := LoadPod(network.Pod); err == nil {
		ipBatch(p.Pid, "link del "+n.Bridge()+"\n", true)
	}
	return nil
}

func adoptNetworkPod(c *container.Container) error {
	if !network.Joined(c) {
		return nil
	}
	for _, n := range c.Config.Networks {
		old := network.LegacyPod(n.Network)
		if _, err := LoadPod(old); err != nil {
			continue
		}
		busy := false
		for _, o := range network.Users(n.Network) {
			busy = busy || o.Config.Pod == old && running(o) == nil
		}
		if busy {
			fmt.Fprintf(os.Stderr, "kaiten: containers on network %s that were started by an older kaiten cannot reach %s until they are restarted\n", n.Network, c.Name)
		} else {
			RemovePod(old)
		}
	}
	if c.Config.Pod == network.Pod {
		return nil
	}
	c.Config.Pod = network.Pod
	return container.Save(c)
}
