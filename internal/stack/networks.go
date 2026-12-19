// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package stack

import (
	"fmt"
	"slices"
	"sort"

	"github.com/Gthamsrim1/kaiten/internal/container"
)

func (s *Stack) networked() bool { return len(s.File.Networks()) > 0 }

func (s *Stack) members(network string) []string {
	var out []string
	for name := range s.File.Services {
		if slices.Contains(s.File.NetworksOf(name), network) {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func (s *Stack) address(network, service string) (string, error) {
	nets := s.File.Networks()
	ni, mi := slices.Index(nets, network), slices.Index(s.members(network), service)
	if ni < 0 || mi < 0 {
		return "", fmt.Errorf("service %s is not on network %s", service, network)
	}
	if ni > 255 || mi > 250 {
		return "", fmt.Errorf("network %s: too many networks or services", network)
	}
	return fmt.Sprintf("10.89.%d.%d", ni, mi+2), nil
}

func (s *Stack) attachments(service string) ([]container.Attachment, error) {
	var out []container.Attachment
	for _, n := range s.File.NetworksOf(service) {
		ip, err := s.address(n, service)
		if err != nil {
			return nil, err
		}
		out = append(out, container.Attachment{Network: n, Bridge: fmt.Sprintf("kb%d", slices.Index(s.File.Networks(), n)), Address: ip + "/24"})
	}
	return out, nil
}

func (s *Stack) networkHosts(service string) []string {
	mine := s.File.NetworksOf(service)
	var out []string
	for other := range s.File.Services {
		for _, n := range s.File.Networks() {
			if !slices.Contains(mine, n) || !slices.Contains(s.File.NetworksOf(other), n) {
				continue
			}
			if ip, err := s.address(n, other); err == nil {
				for _, name := range s.names(other) {
					out = append(out, name+":"+ip)
				}
			}
			break
		}
	}
	sort.Strings(out)
	return out
}
