// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/progress"
	"github.com/Gthamsrim1/kaiten/internal/project"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

func (b *Builder) step(st *state, s project.Step, ctx string, row *progress.Row) (bool, error) {
	switch {
	case s.Run != "":
		return b.run(st, s, row)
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
		return false, fmt.Errorf("empty step")
	}
	return false, nil
}

func (b *Builder) run(st *state, s project.Step, row *progress.Row) (bool, error) {
	if st.img == nil {
		return false, fmt.Errorf("run needs a base image with a shell, not scratch")
	}
	key := cacheKey(st, s)
	cfg := st.cfg
	img, cached, err := b.once("run:"+key, func() (*image.Image, bool, error) {
		if !b.NoCache {
			if img, err := cacheGet(key); err == nil {
				return img, true, nil
			}
		}
		img, err := b.execute(st.img, cfg, s, row)
		if err != nil {
			return nil, false, err
		}
		return img, false, cachePut(key, img.ID)
	})
	if err != nil {
		return false, err
	}
	st.img = img
	return cached, nil
}

func (b *Builder) execute(base *image.Image, stcfg image.Config, s project.Step, row *progress.Row) (*image.Image, error) {
	cfg := container.Config{
		Image: "build", ImageID: base.ID, Cmd: []string{"/bin/sh", "-c", s.Run},
		Env: stcfg.Env, WorkDir: stcfg.WorkingDir, User: stcfg.User,
		Hostname: "kaiten-build", Network: b.Network, Init: true,
	}
	for _, dir := range s.Cache {
		cfg.Mounts = append(cfg.Mounts, container.Mount{Type: "volume", Source: cacheVolume(dir), Target: dir})
	}
	c, err := container.New("", cfg)
	if err != nil {
		return nil, err
	}
	defer runtime.Remove(container.Dir(c.ID))

	code, err := b.runStep(c, row)
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, fmt.Errorf("RUN %s exited with code %d", strings.Join(strings.Fields(s.Run), " "), code)
	}
	if c, err = container.Load(c.ID); err != nil {
		return nil, err
	}
	id, err := runtime.Commit(c, "")
	if err != nil {
		return nil, err
	}
	img, err := image.Get(id)
	if err != nil {
		return nil, err
	}
	img.Config = stcfg
	if len(image.TagsOf(img.ID)) == 0 {
		img.Intermediate = true
	}
	return img, image.Save(img)
}

func (b *Builder) runStep(c *container.Container, row *progress.Row) (int, error) {
	if _, err := runtime.Start(c, false); err != nil {
		return 0, err
	}
	c, err := container.Load(c.ID)
	if err != nil {
		return 0, err
	}
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigs)

	f, err := os.Open(container.Dir(c.ID, "container.log"))
	if err != nil {
		return 0, err
	}
	defer f.Close()
	var pending []byte
	buf := make([]byte, 32<<10)
	for {
		select {
		case <-sigs:
			runtime.Kill(c, syscall.SIGKILL)
			runtime.Wait(c, 10*time.Second)
			return 0, fmt.Errorf("interrupted")
		case <-b.abort:
			runtime.Kill(c, syscall.SIGKILL)
			runtime.Wait(c, 10*time.Second)
			return 0, errCancelled
		default:
		}
		n, _ := f.Read(buf)
		pending = append(pending, buf[:n]...)
		for {
			i := bytes.IndexByte(pending, '\n')
			if i < 0 {
				break
			}
			row.Log(string(pending[:i]))
			pending = pending[i+1:]
		}
		if n > 0 {
			continue
		}
		if !container.Alive(c.State.ShimPid, c.ID) {
			if len(pending) > 0 {
				row.Log(string(pending))
			}
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	c, err = container.Load(c.ID)
	if err != nil {
		return 0, err
	}
	return c.State.ExitCode, nil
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
