// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package compat

import (
	"github.com/Gthamsrim1/kaiten/internal/image"
)

type ImageConfig struct {
	User         string
	Env          []string
	Cmd          []string
	Entrypoint   []string
	WorkingDir   string
	Labels       map[string]string
	StopSignal   string `json:",omitempty"`
	ExposedPorts map[string]struct{}
	Volumes      map[string]struct{}
	Healthcheck  *image.Healthcheck `json:",omitempty"`
}

type RootFS struct {
	Type   string
	Layers []string
}

type ImageJSON struct {
	Id           string
	RepoTags     []string
	RepoDigests  []string
	Created      string
	Architecture string
	Os           string
	Size         int64
	Author       string
	Comment      string
	Config       ImageConfig
	RootFS       RootFS
}

func Image(img *image.Image) ImageJSON {
	c := img.Config
	j := ImageJSON{Id: img.ID, RepoTags: image.TagsOf(img.ID), RepoDigests: img.RepoDigests,
		Created: stamp(img.Created), Architecture: img.Architecture, Os: img.OS, Size: img.Size, Author: img.Author, Comment: img.Comment,
		Config: ImageConfig{User: c.User, Env: c.Env, Cmd: c.Cmd, Entrypoint: c.Entrypoint, WorkingDir: c.WorkingDir,
			Labels: c.Labels, StopSignal: c.StopSignal, ExposedPorts: c.ExposedPorts, Volumes: c.Volumes, Healthcheck: c.Healthcheck},
		RootFS: RootFS{Type: "layers", Layers: img.Layers}}
	if j.RepoTags == nil {
		j.RepoTags = []string{}
	}
	if j.RepoDigests == nil {
		j.RepoDigests = []string{}
	}
	if j.Os == "" {
		j.Os = "linux"
	}
	return j
}
