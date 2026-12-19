// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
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
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/logfile"
	"github.com/Gthamsrim1/kaiten/internal/platform"
	"github.com/Gthamsrim1/kaiten/internal/progress"
	"github.com/Gthamsrim1/kaiten/internal/project"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

func (b *Builder) step(st *state, s project.Step, ctx string, row *progress.Row) (bool, error) {
	switch {
	case s.Run != "":
		return b.run(st, s, ctx, row)
	case s.Copy != "":
		return b.copy(st, s.Copy, ctx, s.Add)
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

func (b *Builder) run(st *state, s project.Step, ctx string, row *progress.Row) (bool, error) {
	if st.img == nil {
		return false, fmt.Errorf("run needs a base image with a shell, not scratch")
	}
	if err := b.checkRequired(s); err != nil {
		return false, err
	}
	key := cacheKey(st, s, ctx)
	cfg := st.cfg
	img, cached, err := b.once("run:"+key, func() (*image.Image, bool, error) {
		if !b.NoCache {
			if img, err := cacheGet(key); err == nil {
				return img, true, nil
			}
		}
		img, err := b.execute(st.img, cfg, s, ctx, row)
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

func (b *Builder) execute(base *image.Image, stcfg image.Config, s project.Step, ctx string, row *progress.Row) (*image.Image, error) {
	cmd := []string{"/bin/sh", "-c", s.Run}
	if len(s.Shell) > 0 {
		cmd = append(append([]string(nil), s.Shell...), s.Run)
	}
	cfg := container.Config{
		Image: "build", ImageID: base.ID, Cmd: cmd,
		Env: stcfg.Env, WorkDir: stcfg.WorkingDir, User: stcfg.User,
		Hostname: "kaiten-build", Network: b.Network, Init: true,
	}
	if err := platform.Runnable(base.Architecture); err != nil {
		return nil, err
	}
	extra, env, cleanup, err := b.runMounts(ctx, s)
	defer cleanup()
	if err != nil {
		return nil, err
	}
	cfg.Mounts, cfg.Env = extra, append(append([]string(nil), cfg.Env...), env...)
	for _, dir := range s.Cache {
		if _, err := container.CreateVolume(cacheVolume(dir), map[string]string{container.LabelCache: dir}); err != nil {
			return nil, err
		}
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
	dropMountPoints(container.Dir(c.ID, "upper"), extra)
	id, err := runtime.Commit(c, "", image.Changes{})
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

	var stop error
	var line []byte
	done := func() bool {
		select {
		case <-sigs:
			stop = fmt.Errorf("interrupted")
		case <-b.abort:
			stop = errCancelled
		default:
			return !container.Alive(c.State.ShimPid, c.ID)
		}
		runtime.Kill(c, syscall.SIGKILL)
		runtime.Wait(c, 10*time.Second)
		return true
	}
	logfile.Read(container.Dir(c.ID, "container.log"), logfile.Options{Tail: -1, Follow: true, Events: true, Done: done},
		func(e logfile.Entry) error {
			if e.Stream == logfile.Event {
				if bytes.HasPrefix(e.Line, []byte("exit ")) {
					return errExited
				}
				return nil
			}
			if line = append(line, e.Line...); !e.Partial {
				row.Log(string(line))
				line = line[:0]
			}
			return nil
		})
	if stop != nil {
		return 0, stop
	}
	if len(line) > 0 {
		row.Log(string(line))
	}
	runtime.Wait(c, 10*time.Second)
	c, err = container.Load(c.ID)
	if err != nil {
		return 0, err
	}
	return c.State.ExitCode, nil
}

var errExited = errors.New("exited")

func cacheKey(st *state, s project.Step, ctx string) string {
	parts := []any{st.img.ID, s.Run, s.Cache, st.cfg.Env, st.cfg.WorkingDir, st.cfg.User}
	if len(s.Shell) > 0 || len(s.Mounts) > 0 {
		parts = append(parts, s.Shell, mountsKey(ctx, s))
	}
	data, _ := json.Marshal(parts)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func cacheVolume(dir string) string {
	return "kaiten-cache" + regexp.MustCompile(`[^a-zA-Z0-9]+`).ReplaceAllString(strings.TrimSuffix(dir, "/"), "-")
}
