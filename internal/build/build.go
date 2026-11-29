// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/project"
	"github.com/Gthamsrim1/kaiten/internal/registry"
)

type Builder struct {
	Dir     string
	Recipes map[string]*project.Recipe
	Tag     func(name string) string
	Network string
	Pull    string
	NoCache bool
	Out     io.Writer
	built   map[string]*image.Image
	depth   int
}

type state struct {
	img *image.Image
	cfg image.Config
}

func (b *Builder) Build(name string) (*image.Image, error) {
	if img, ok := b.built[name]; ok {
		return img, nil
	}
	if b.depth == 0 {
		unlock, err := home.RLock("store")
		if err != nil {
			return nil, err
		}
		defer unlock()
	}
	b.depth++
	defer func() { b.depth-- }()
	if b.built == nil {
		b.built = map[string]*image.Image{}
	}
	r := b.Recipes[name]
	if r == nil {
		return nil, fmt.Errorf("no image recipe %q", name)
	}
	if r.Dockerfile != "" {
		return b.buildDockerfile(name, r)
	}

	st, err := b.base(r.From)
	if err != nil {
		return nil, err
	}
	for k, v := range r.Env {
		st.cfg.Env = setEnv(st.cfg.Env, k, v)
	}
	sort.Strings(st.cfg.Env)
	if r.Workdir != "" {
		st.cfg.WorkingDir = r.Workdir
	}
	if r.User != "" {
		st.cfg.User = r.User
	}

	ctx := b.path(r.Context)
	for i, step := range r.Steps {
		fmt.Fprintf(b.Out, "[%s %d/%d] %s\n", name, i+1, len(r.Steps), describe(step))
		if err := b.step(st, step, ctx); err != nil {
			return nil, fmt.Errorf("image %s, step %d: %w", name, i+1, err)
		}
	}

	finish(st, r)
	img, err := image.NewLocal(st.img, nil, st.cfg)
	if err != nil {
		return nil, err
	}
	img.Intermediate = false
	if err := image.Save(img); err != nil {
		return nil, err
	}
	if b.Tag != nil && !strings.HasPrefix(name, "@") {
		if err := image.Tag(b.Tag(name), img.ID); err != nil {
			return nil, err
		}
		fmt.Fprintf(b.Out, "Built %s (%s)\n", b.Tag(name), image.ShortID(img.ID))
	}
	b.built[name] = img
	return img, nil
}

func (b *Builder) path(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(b.Dir, p)
}

func (b *Builder) base(from string) (*state, error) {
	if from == "scratch" {
		return &state{}, nil
	}
	var img *image.Image
	var err error
	if b.Recipes[from] != nil {
		img, err = b.Build(from)
	} else {
		img, err = registry.Ensure(from, b.Pull, b.Out)
	}
	if err != nil {
		return nil, err
	}
	cfg := img.Config
	cfg.Env = append([]string(nil), cfg.Env...)
	return &state{img: img, cfg: cfg}, nil
}

func finish(st *state, r *project.Recipe) {
	if len(r.Entrypoint) > 0 {
		st.cfg.Entrypoint, st.cfg.Cmd = r.Entrypoint, nil
	}
	if len(r.Cmd) > 0 {
		st.cfg.Cmd = r.Cmd
	}
	if r.StopSignal != "" {
		st.cfg.StopSignal = r.StopSignal
	}
	for _, p := range r.Expose {
		if st.cfg.ExposedPorts == nil {
			st.cfg.ExposedPorts = map[string]struct{}{}
		}
		if !strings.Contains(p, "/") {
			p += "/tcp"
		}
		st.cfg.ExposedPorts[p] = struct{}{}
	}
	for k, v := range r.Labels {
		if st.cfg.Labels == nil {
			st.cfg.Labels = map[string]string{}
		}
		st.cfg.Labels[k] = v
	}
}

func (st *state) commitLayer(entries []layer.Entry) error {
	img, err := image.NewLocal(st.img, [][]layer.Entry{entries}, st.cfg)
	if err != nil {
		return err
	}
	if len(image.TagsOf(img.ID)) == 0 {
		img.Intermediate = true
		if err := image.Save(img); err != nil {
			return err
		}
	}
	st.img = img
	return nil
}

func describe(s project.Step) string {
	switch {
	case s.Run != "":
		return "run " + strings.ReplaceAll(s.Run, "\n", " ")
	case s.Copy != "":
		return "copy " + s.Copy
	case s.Workdir != "":
		return "workdir " + s.Workdir
	case s.User != "":
		return "user " + s.User
	}
	return fmt.Sprintf("env %v", s.Env)
}

func setEnv(env []string, k, v string) []string {
	for i, e := range env {
		if strings.HasPrefix(e, k+"=") {
			env[i] = k + "=" + v
			return env
		}
	}
	return append(env, k+"="+v)
}
