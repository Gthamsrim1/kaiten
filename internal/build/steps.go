// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/project"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

func (b *Builder) step(st *state, s project.Step, ctx string) error {
	switch {
	case s.Run != "":
		return b.run(st, s)
	case s.Copy != "":
		return b.copy(st, s.Copy, ctx)
	case s.Workdir != "":
		if path.IsAbs(s.Workdir) {
			st.cfg.WorkingDir = path.Clean(s.Workdir)
		} else {
			st.cfg.WorkingDir = path.Join("/", st.cfg.WorkingDir, s.Workdir)
		}
	case s.User != "":
		st.cfg.User = s.User
	case len(s.Env) > 0:
		keys := make([]string, 0, len(s.Env))
		for k := range s.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			st.cfg.Env = setEnv(st.cfg.Env, k, s.Env[k])
		}
	default:
		return fmt.Errorf("empty step")
	}
	return nil
}

func (b *Builder) run(st *state, s project.Step) error {
	if st.img == nil {
		return fmt.Errorf("run needs a base image with a shell, not scratch")
	}
	key := cacheKey(st, s)
	if !b.NoCache {
		if img, err := cacheGet(key); err == nil {
			fmt.Fprintln(b.Out, " => CACHED")
			st.img = img
			return nil
		}
	}

	cfg := container.Config{
		Image: "build", ImageID: st.img.ID, Cmd: []string{"/bin/sh", "-c", s.Run},
		Env: st.cfg.Env, WorkDir: st.cfg.WorkingDir, User: st.cfg.User,
		Hostname: "kaiten-build", Network: b.Network, Init: true,
	}
	for _, dir := range s.Cache {
		cfg.Mounts = append(cfg.Mounts, container.Mount{Type: "volume", Source: cacheVolume(dir), Target: dir})
	}
	c, err := container.New("", cfg)
	if err != nil {
		return err
	}
	defer runtime.Remove(container.Dir(c.ID))

	code, err := runtime.Start(c, true)
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("command failed with exit code %d: %s", code, s.Run)
	}
	c, err = container.Load(c.ID)
	if err != nil {
		return err
	}
	id, err := runtime.Commit(c, "")
	if err != nil {
		return err
	}
	img, err := image.Get(id)
	if err != nil {
		return err
	}
	img.Config = st.cfg
	if len(image.TagsOf(img.ID)) == 0 {
		img.Intermediate = true
	}
	if err := image.Save(img); err != nil {
		return err
	}
	st.img = img
	return cachePut(key, img.ID)
}

func cacheKey(st *state, s project.Step) string {
	data, _ := json.Marshal([]any{st.img.ID, s.Run, s.Cache, st.cfg.Env, st.cfg.WorkingDir, st.cfg.User})
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func cachePath() string { return home.Path("buildcache.json") }

func cacheGet(key string) (*image.Image, error) {
	cache := map[string]string{}
	if err := home.ReadJSON(cachePath(), &cache); err != nil {
		return nil, err
	}
	id, ok := cache[key]
	if !ok {
		return nil, image.ErrNotFound
	}
	return image.Get(id)
}

func cachePut(key, id string) error {
	unlock, err := home.Lock("buildcache")
	if err != nil {
		return err
	}
	defer unlock()
	cache := map[string]string{}
	home.ReadJSON(cachePath(), &cache)
	cache[key] = id
	return home.WriteJSON(cachePath(), cache)
}

func cacheVolume(dir string) string {
	return "kaiten-cache" + regexp.MustCompile(`[^a-zA-Z0-9]+`).ReplaceAllString(strings.TrimSuffix(dir, "/"), "-")
}
