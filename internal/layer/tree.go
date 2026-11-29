// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layer

import (
	"sort"
	"strings"
)

type Node struct {
	Entry    *Entry
	Children map[string]*Node
}

func newDir(p string) *Node {
	return &Node{Entry: &Entry{Path: p, Kind: Dir, Mode: 0o755}, Children: map[string]*Node{}}
}

func Merge(layers ...[]Entry) *Node {
	root := newDir("")

	for _, entries := range layers {
		for i := range entries {
			e := &entries[i]
			switch e.Kind {
			case Whiteout:
				if parent, name := lookupParent(root, e.Path); parent != nil {
					delete(parent.Children, name)
				}
			case Opaque:
				if n := lookup(root, e.Path); n != nil && n.Children != nil {
					n.Children = map[string]*Node{}
				}
			}
		}

		for i := range entries {
			if k := entries[i].Kind; k != Whiteout && k != Opaque {
				add(root, &entries[i])
			}
		}
	}
	return root
}

func add(root *Node, e *Entry) {
	if e.Path == "" {
		root.Entry = e
		return
	}

	parent := root
	parts := strings.Split(e.Path, "/")
	for _, part := range parts[:len(parts)-1] {
		child := parent.Children[part]
		if child == nil || child.Children == nil {
			child = newDir(strings.TrimPrefix(parent.Entry.Path+"/"+part, "/"))
			parent.Children[part] = child
		}
		parent = child
	}

	name := parts[len(parts)-1]
	existing := parent.Children[name]

	switch e.Kind {
	case Dir:
		if existing != nil && existing.Children != nil {
			existing.Entry = e
			return
		}
		parent.Children[name] = &Node{Entry: e, Children: map[string]*Node{}}
	case Hardlink:
		if target := lookup(root, e.Link); target != nil && target.Children == nil {
			parent.Children[name] = &Node{Entry: target.Entry}
		}
	default:
		parent.Children[name] = &Node{Entry: e}
	}
}

func lookup(root *Node, p string) *Node {
	n := root
	if p == "" {
		return n
	}
	for _, part := range strings.Split(p, "/") {
		if n.Children == nil {
			return nil
		}
		if n = n.Children[part]; n == nil {
			return nil
		}
	}
	return n
}

func lookupParent(root *Node, p string) (*Node, string) {
	i := strings.LastIndex(p, "/")
	parent := root
	if i >= 0 {
		parent = lookup(root, p[:i])
	}
	if parent == nil || parent.Children == nil {
		return nil, ""
	}
	return parent, p[i+1:]
}

func Walk(n *Node, p string, fn func(p string, n *Node)) {
	fn(p, n)
	for _, name := range sortedNames(n) {
		Walk(n.Children[name], strings.TrimPrefix(p+"/"+name, "/"), fn)
	}
}

func sortedNames(n *Node) []string {
	names := make([]string, 0, len(n.Children))
	for name := range n.Children {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
