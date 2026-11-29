// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/progress"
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
	board   *progress.Board
	failed  *progress.Row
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
		b.board, b.failed = progress.New(b.Out, progress.Build, ""), nil
		img, err := b.nested(name)
		b.report(img, name, err)
		return img, err
	}
	return b.nested(name)
}

func (b *Builder) nested(name string) (*image.Image, error) {
	if img, ok := b.built[name]; ok {
		return img, nil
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

	for _, step := range r.Steps {
		if m := fromFlag.FindStringSubmatch(step.Copy); m != nil && b.Recipes[m[1]] != nil {
			if _, err := b.nested(m[1]); err != nil {
				return nil, err
			}
		}
	}

	label := stageLabel(name)
	total := 1
	for _, s := range r.Steps {
		if s.Run != "" || s.Copy != "" || s.Workdir != "" {
			total++
		}
	}
	st, err := b.base(r.From, fmt.Sprintf("[%s1/%d] FROM %s", label, total, fromName(r.From)))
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
	n := 1
	for _, step := range r.Steps {
		var row *progress.Row
		if step.Run != "" || step.Copy != "" || step.Workdir != "" {
			n++
			row = b.board.Add(fmt.Sprintf("[%s%d/%d] %s", label, n, total, describe(step)), "")
			row.Start("")
		}
		cached, err := b.step(st, step, ctx, row)
		if err != nil {
			if row != nil {
				row.Finish(progress.Failed, err.Error())
				b.failed = row
			}
			return nil, err
		}
		if row != nil {
			if cached {
				row.Finish(progress.Cached, "")
			} else {
				row.Finish(progress.Done, "")
			}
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
	}
	b.built[name] = img
	return img, nil
}

func (b *Builder) report(img *image.Image, name string, err error) {
	if err == nil {
		row := b.board.Add("exporting to image", "")
		row.Start("")
		b.board.Sub("writing image "+img.ID, "").Finish(progress.Done, "")
		if b.Tag != nil {
			b.board.Sub("naming to "+qualified(b.Tag(name)), "").Finish(progress.Done, "")
		}
		row.Finish(progress.Done, "")
	}
	b.board.Stop()
	if err != nil && b.failed != nil {
		fmt.Fprintf(b.Out, "------\n > %s:\n", strings.TrimPrefix(b.failed.Name(), "ERROR "))
		for _, l := range b.failed.Tail() {
			fmt.Fprintln(b.Out, l)
		}
		fmt.Fprintln(b.Out, "------")
	}
}

var fromFlag = regexp.MustCompile(`--from=(\S+)`)

func stageLabel(name string) string {
	if i := strings.LastIndex(name, "/"); strings.HasPrefix(name, "@") && i >= 0 {
		name = name[i+1:]
		if _, err := strconv.Atoi(name); err == nil {
			name = "stage-" + name
		}
	}
	if name == "image" {
		return ""
	}
	return name + " "
}

func fromName(from string) string {
	if strings.HasPrefix(from, "@") {
		return strings.TrimSpace(stageLabel(from))
	}
	if r, err := image.ParseRef(from); err == nil {
		return r.Registry + "/" + r.Repo + ":" + r.Reference()
	}
	return from
}

func qualified(tag string) string {
	if r, err := image.ParseRef(tag); err == nil {
		return r.Registry + "/" + r.Repo + ":" + r.Reference()
	}
	return tag
}

func (b *Builder) path(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(b.Dir, p)
}

func (b *Builder) base(from, title string) (*state, error) {
	if from == "scratch" {
		return &state{}, nil
	}
	var img *image.Image
	var err error
	if b.Recipes[from] != nil {
		img, err = b.nested(from)
		row := b.board.Add(title, "")
		row.Finish(progress.Done, "")
	} else {
		row := b.board.Add(title, "")
		row.Start("")
		img, err = registry.EnsureWith(from, b.Pull, progress.NestedPull(b.board))
		if err != nil {
			row.Finish(progress.Failed, err.Error())
		} else {
			row.Finish(progress.Done, "")
		}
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

func (st *state) commitLayer(entries []layer.Entry) (bool, error) {
	existed := image.HasLayer(image.LayerDigest(entries))
	img, err := image.NewLocal(st.img, [][]layer.Entry{entries}, st.cfg)
	if err != nil {
		return false, err
	}
	if len(image.TagsOf(img.ID)) == 0 {
		img.Intermediate = true
		if err := image.Save(img); err != nil {
			return false, err
		}
	}
	st.img = img
	return existed, nil
}

func describe(s project.Step) string {
	switch {
	case s.Run != "":
		return "RUN " + strings.Join(strings.Fields(s.Run), " ")
	case s.Copy != "":
		return "COPY " + fromFlag.ReplaceAllStringFunc(s.Copy, func(m string) string {
			return "--from=" + strings.TrimSpace(stageLabel(fromFlag.FindStringSubmatch(m)[1]))
		})
	case s.Workdir != "":
		return "WORKDIR " + s.Workdir
	case s.User != "":
		return "USER " + s.User
	}
	keys := make([]string, 0, len(s.Env))
	for k := range s.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for i, k := range keys {
		keys[i] = k + "=" + s.Env[k]
	}
	return "ENV " + strings.Join(keys, " ")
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
