// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package network

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/events"
	"github.com/Gthamsrim1/kaiten/internal/home"
)

const Pod = "_net"

var (
	ErrNotFound = errors.New("no such network")
	reserved    = map[string]bool{"host": true, "none": true, "bridge": true, "pasta": true, "default": true, "pod": true}
)

type Network struct {
	Name    string
	ID      string
	Subnet  int
	Created time.Time
	Labels  map[string]string `json:",omitempty"`
	Leases  map[string]string `json:",omitempty"`
}

func validName(name string) bool {
	if name == "" || len(name) > 64 || name[0] == '.' || name[0] == '_' || name[0] == '-' {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '.' || r == '-') {
			return false
		}
	}
	return true
}

func path(name string) string { return home.Path("networks", name+".json") }

func LegacyPod(name string) string { return "net." + name }

func Joined(c *container.Container) bool {
	return c.Config.Pod == Pod || len(c.Config.Networks) == 1 && c.Config.Pod == LegacyPod(c.Config.Networks[0].Network)
}

func (n *Network) Bridge() string { return fmt.Sprintf("kb%d", n.Subnet) }

func (n *Network) Gateway() string { return fmt.Sprintf("10.90.%d.1", n.Subnet) }

func (n *Network) CIDR() string { return fmt.Sprintf("10.90.%d.0/24", n.Subnet) }

func Get(name string) (*Network, error) {
	if !validName(name) {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, name)
	}
	var n Network
	if err := home.ReadJSON(path(name), &n); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: %s", ErrNotFound, name)
		}
		return nil, err
	}
	return &n, nil
}

func List() ([]*Network, error) {
	files, _ := filepath.Glob(home.Path("networks", "*.json"))
	var out []*Network
	for _, f := range files {
		if n, err := Get(strings.TrimSuffix(filepath.Base(f), ".json")); err == nil {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func Create(name string, labels map[string]string) (*Network, error) {
	if !validName(name) || reserved[name] || strings.HasPrefix(name, "container:") {
		return nil, fmt.Errorf("invalid network name %q", name)
	}
	unlock, err := home.Lock("networks")
	if err != nil {
		return nil, err
	}
	defer unlock()
	if _, err := Get(name); err == nil {
		return nil, fmt.Errorf("network %s already exists", name)
	}
	all, _ := List()
	used := map[int]bool{}
	for _, o := range all {
		used[o.Subnet] = true
	}
	n := &Network{Name: name, Created: time.Now(), Labels: labels}
	for n.Subnet = 0; used[n.Subnet]; n.Subnet++ {
	}
	if n.Subnet > 255 {
		return nil, errors.New("no free subnet: remove unused networks")
	}
	id := make([]byte, 32)
	rand.Read(id)
	n.ID = hex.EncodeToString(id)
	if err := home.WriteJSON(path(name), n); err != nil {
		return nil, err
	}
	events.Record("network", "create", n.ID, events.With(labels, events.Named(name)))
	return n, nil
}

func Users(name string) []*container.Container {
	list, _ := container.List()
	var out []*container.Container
	for _, c := range list {
		for _, a := range c.Config.Networks {
			if a.Network == name && Joined(c) {
				out = append(out, c)
			}
		}
	}
	return out
}

func Remove(name string) error {
	n, err := Get(name)
	if err != nil {
		return err
	}
	if users := Users(name); len(users) > 0 {
		return fmt.Errorf("network %s is used by container %s", name, users[0].Name)
	}
	if err := os.Remove(path(name)); err != nil {
		return err
	}
	events.Record("network", "destroy", n.ID, events.With(n.Labels, events.Named(name)))
	return nil
}
