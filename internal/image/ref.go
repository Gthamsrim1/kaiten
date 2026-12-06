// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package image

import (
	"fmt"
	"net"
	"strings"
)

const (
	DockerHub     = "docker.io"
	DockerHubHost = "registry-1.docker.io"
)

type Ref struct {
	Registry string
	Repo     string
	Tag      string
	Digest   string
}

func ParseRef(s string) (Ref, error) {
	if s == "" || strings.ContainsAny(s, " \t") {
		return Ref{}, fmt.Errorf("invalid reference %q", s)
	}

	var r Ref
	if i := strings.Index(s, "@"); i >= 0 {
		s, r.Digest = s[:i], s[i+1:]
	}
	if i := strings.LastIndex(s, ":"); i > strings.LastIndex(s, "/") {
		s, r.Tag = s[:i], s[i+1:]
	}

	first, rest, found := strings.Cut(s, "/")
	if found && (strings.ContainsAny(first, ".:") || first == "localhost") {
		r.Registry, r.Repo = first, rest
	} else {
		r.Registry, r.Repo = DockerHub, s
	}
	if r.Registry == "index.docker.io" {
		r.Registry = DockerHub
	}
	if r.Registry == DockerHub && !strings.Contains(r.Repo, "/") {
		r.Repo = "library/" + r.Repo
	}
	if r.Tag == "" && r.Digest == "" {
		r.Tag = "latest"
	}
	if r.Repo == "" || r.Repo != strings.ToLower(r.Repo) {
		return Ref{}, fmt.Errorf("invalid reference %q: repository must be lowercase", s)
	}
	return r, nil
}

func (r Ref) Host() string {
	if r.Registry == DockerHub {
		return DockerHubHost
	}
	return r.Registry
}

func (r Ref) Reference() string {
	if r.Digest != "" {
		return r.Digest
	}
	return r.Tag
}

func (r Ref) Repository() string {
	if r.Registry == DockerHub {
		return strings.TrimPrefix(r.Repo, "library/")
	}
	return r.Registry + "/" + r.Repo
}

func (r Ref) Name() string {
	if r.Digest != "" && r.Tag == "" {
		return r.Repository() + "@" + r.Digest
	}
	return r.Repository() + ":" + r.Tag
}

func (r Ref) String() string { return r.Name() }

func onLoopback(source string) bool {
	host, _, _ := strings.Cut(source, "/")
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return host == "localhost" || net.ParseIP(strings.Trim(host, "[]")).IsLoopback()
}
