// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package project

import (
	"fmt"
	"path"
	"strings"

	"gopkg.in/yaml.v3"
)

type Secret struct{ Name, File, Target string }

type composeSecret struct {
	File string `yaml:"file"`
}

type secretRef struct {
	Source string `yaml:"source"`
	Target string `yaml:"target"`
}

func (r *secretRef) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		r.Source = n.Value
		return nil
	}
	type plain secretRef
	return n.Decode((*plain)(r))
}

func (f *File) secrets(service string, refs []secretRef, defined map[string]composeSecret) ([]Secret, error) {
	var out []Secret
	for _, r := range refs {
		def, ok := defined[r.Source]
		if !ok {
			return nil, fmt.Errorf("service %s: unknown secret %q", service, r.Source)
		}
		if def.File == "" {
			f.Warnings = append(f.Warnings, "service "+service+": secret "+r.Source+" is ignored; only secrets read from a file are supported")
			continue
		}
		target := r.Target
		if target == "" {
			target = r.Source
		}
		if !path.IsAbs(target) {
			target = path.Join("/run/secrets", target)
		}
		out = append(out, Secret{Name: r.Source, File: def.File, Target: target})
	}
	return out, nil
}

type labels map[string]string

func (l *labels) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.MappingNode {
		return n.Decode((*map[string]string)(l))
	}
	var list []string
	if err := n.Decode(&list); err != nil {
		return err
	}
	*l = labels{}
	for _, item := range list {
		k, v, _ := strings.Cut(item, "=")
		(*l)[k] = v
	}
	return nil
}

type Hosts []string

func (h *Hosts) UnmarshalYAML(n *yaml.Node) error {
	add := func(name, addr string) {
		*h = append(*h, strings.TrimSpace(name)+":"+strings.Trim(strings.TrimSpace(addr), "[]"))
	}
	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			add(n.Content[i].Value, n.Content[i+1].Value)
		}
	case yaml.SequenceNode:
		for _, item := range n.Content {
			i := strings.IndexAny(item.Value, "=:")
			if i <= 0 {
				return fmt.Errorf("line %d: extra_hosts: want HOST:IP, got %q", item.Line, item.Value)
			}
			add(item.Value[:i], item.Value[i+1:])
		}
	default:
		return fmt.Errorf("line %d: extra_hosts: want a list or a mapping", n.Line)
	}
	return nil
}
