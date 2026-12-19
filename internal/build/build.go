// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/platform"
	"github.com/Gthamsrim1/kaiten/internal/progress"
	"github.com/Gthamsrim1/kaiten/internal/project"
	"github.com/Gthamsrim1/kaiten/internal/registry"
)

type Builder struct {
	Dir string

	Platform string
	Recipes  map[string]*project.Recipe
	Tag      func(name string) string
	Network  string
	Pull     string
	NoCache  bool
	Secrets  map[string]string
	SSH      map[string]string
	Out      io.Writer
	board    *progress.Board
	failed   *progress.Row
	mu       sync.Mutex
	wg       sync.WaitGroup
	jobs     map[string]*job
	abort    chan struct{}
	aborted  bool
}

type state struct {
	img *image.Image
	cfg image.Config

	platform platform.Platform
}

func (b *Builder) Build(name string) (*image.Image, error) {
	if err := b.checkCycles(name); err != nil {
		return nil, err
	}
	unlock, err := home.RLock("store")
	if err != nil {
		return nil, err
	}
	defer unlock()
	title := "build " + name
	if b.Tag != nil {
		title = "build " + b.Tag(name)
	}
	b.mu.Lock()
	b.board, b.failed, b.abort, b.aborted = progress.New(b.Out, progress.Build, title), nil, make(chan struct{}), false
	b.mu.Unlock()
	start := time.Now()
	img, err := b.nested(name)
	b.wg.Wait()
	b.report(img, name, err, time.Since(start))
	return img, err
}

func (b *Builder) nested(name string) (*image.Image, error) {
	img, _, err := b.once("stage:"+name, func() (*image.Image, bool, error) {
		img, err := b.stage(name)
		return img, false, err
	})
	return img, err
}

func (b *Builder) fail(row *progress.Row, err error) {
	b.mu.Lock()
	first := b.failed == nil && !errors.Is(err, errCancelled)
	if first {
		b.failed = row
	}
	b.mu.Unlock()
	if !first {
		row.Finish(progress.Failed, "cancelled")
		return
	}
	row.Finish(progress.Failed, err.Error())
}

func (b *Builder) stage(name string) (*image.Image, error) {
	r := b.recipe(name)
	if r == nil {
		return nil, fmt.Errorf("no image recipe %q", name)
	}
	if r.Dockerfile != "" {
		return b.buildDockerfile(name, r)
	}
	for _, d := range b.deps(r) {
		b.start(d)
	}

	label := stageLabel(name)
	total := 1
	for _, s := range r.Steps {
		if s.Run != "" || s.Copy != "" || s.Workdir != "" {
			total++
		}
	}
	want := r.Platform
	if want == "" {
		want = b.Platform
	}
	target, err := platform.Parse(want)
	if err != nil {
		return nil, err
	}
	st, err := b.base(target, r.From, fmt.Sprintf("[%s1/%d] FROM %s", label, total, fromName(r.From)))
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
	var history []image.History
	if st.img != nil {
		history = st.img.LayerHistory()
	}
	for _, step := range r.Steps {
		before := st.layers()
		if b.cancelled() {
			return nil, errCancelled
		}
		var row *progress.Row
		if step.Run != "" || step.Copy != "" || step.Workdir != "" {
			n++
			row = b.board.Add(fmt.Sprintf("[%s%d/%d] %s", label, n, total, describe(step)), "")
			if m := fromFlag.FindStringSubmatch(step.Copy); m != nil && b.recipe(m[1]) != nil {
				b.nested(m[1])
			}
			row.Start("")
		}
		cached, err := b.step(st, step, ctx, row)
		if err != nil {
			if row != nil {
				b.fail(row, err)
			}
			return nil, err
		}
		history = image.Record(history, before, st.layers(), describe(step))
		if row != nil {
			if cached {
				row.Finish(progress.Cached, "")
			} else {
				row.Finish(progress.Done, "")
			}
		}
	}

	finish(st, r)
	img, err := image.NewFor(st.platform.Arch, st.img, nil, st.cfg)
	if err != nil {
		return nil, err
	}
	img.Intermediate, img.History = false, history
	if err := image.Save(img); err != nil {
		return nil, err
	}
	if b.Tag != nil && !strings.HasPrefix(name, "@") {
		if err := image.Tag(b.Tag(name), img.ID); err != nil {
			return nil, err
		}
	}
	return img, nil
}

func (b *Builder) report(img *image.Image, name string, err error, took time.Duration) {
	steps, reused := b.board.Counts()
	if err != nil {
		what := "build failed"
		if b.failed != nil {
			what += " at " + b.failed.Name()
		}
		var box []string
		if b.failed != nil {
			if tail := b.failed.Tail(); len(tail) > 0 {
				box = append(box, "   ╭─ last output")
				for _, l := range tail {
					box = append(box, "   │ "+l)
				}
				box = append(box, "   ╰─")
			}
		}
		b.board.Done(false, what, box...)
		b.board.Stop()
		return
	}
	label := name
	if b.Tag != nil {
		label = b.Tag(name)
	}
	summary := fmt.Sprintf("built %s · %d steps", label, steps)
	if reused > 0 {
		summary += fmt.Sprintf(", %d reused", reused)
	}
	summary += " · " + progress.Seconds(took)
	b.board.Done(true, summary, fmt.Sprintf("   image %s · %s", image.ShortID(img.ID), progress.Human(img.Size)))
	b.board.Stop()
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

func (b *Builder) path(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(b.Dir, p)
}

func (b *Builder) base(target platform.Platform, from, title string) (*state, error) {
	if from == "scratch" {
		return &state{platform: target}, nil
	}
	var img *image.Image
	var err error
	if b.recipe(from) != nil {
		img, err = b.nested(from)
		row := b.board.Add(title, "")
		row.Finish(progress.Done, "")
	} else {
		row := b.board.Add(title, "")
		row.Start("")
		img, err = b.pull(from, target)
		if err != nil {
			b.fail(row, err)
		} else {
			row.Finish(progress.Done, "")
		}
	}
	if err != nil {
		return nil, err
	}
	cfg := img.Config
	cfg.Env = append([]string(nil), cfg.Env...)
	return &state{img: img, cfg: cfg, platform: target}, nil
}

func (b *Builder) pull(ref string, p platform.Platform) (*image.Image, error) {
	img, _, err := b.once("pull:"+ref+" "+p.String(), func() (*image.Image, bool, error) {
		if !p.Native() {
			img, err := registry.EnsurePlatform(ref, b.Pull, p, progress.NestedPull(b.board))
			return img, false, err
		}
		img, err := registry.EnsureWith(ref, b.Pull, progress.NestedPull(b.board))
		return img, false, err
	})
	return img, err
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
	for _, v := range r.Volumes {
		if st.cfg.Volumes == nil {
			st.cfg.Volumes = map[string]struct{}{}
		}
		st.cfg.Volumes[v] = struct{}{}
	}
	if r.Health != nil {
		st.cfg.Healthcheck = r.Health
	}
}

func (st *state) layers() int {
	if st.img == nil {
		return 0
	}
	return len(st.img.Layers)
}

func (st *state) commitLayer(entries []layer.Entry) (bool, error) {
	existed := image.HasLayer(image.LayerDigest(entries))
	img, err := image.NewFor(st.platform.Arch, st.img, [][]layer.Entry{entries}, st.cfg)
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
		verb := "COPY "
		if s.Add {
			verb = "ADD "
		}
		return verb + fromFlag.ReplaceAllStringFunc(s.Copy, func(m string) string {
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
