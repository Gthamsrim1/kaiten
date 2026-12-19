// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package project

import (
	"fmt"
	"regexp"
	"sort"

	"gopkg.in/yaml.v3"
)

type Networks []string

var networkName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

func (n *Networks) UnmarshalYAML(node *yaml.Node) error {
	var names []string
	switch node.Kind {
	case yaml.SequenceNode:
		if err := node.Decode(&names); err != nil {
			return err
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			names = append(names, node.Content[i].Value)
		}
	default:
		return fmt.Errorf("networks: want a list or a mapping")
	}
	for _, name := range names {
		if !networkName.MatchString(name) {
			return fmt.Errorf("networks: invalid name %q", name)
		}
	}
	sort.Strings(names)
	*n = names
	return nil
}

func (f *File) Networks() []string {
	seen := map[string]bool{}
	for _, s := range f.Services {
		if len(s.AllowNet) > 0 && len(s.Networks) == 0 {
			seen["default"] = true
		}
		for _, n := range s.Networks {
			seen[n] = true
		}
	}
	if len(seen) == 0 {
		return nil
	}
	for _, s := range f.Services {
		if len(s.Networks) == 0 {
			seen["default"] = true
		}
	}
	out := make([]string, 0, len(seen))
	for n := range seen {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func (f *File) NetworksOf(service string) []string {
	if s := f.Services[service]; s != nil && len(s.Networks) > 0 {
		return s.Networks
	}
	return []string{"default"}
}
