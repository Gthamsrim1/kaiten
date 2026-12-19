// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
)

func Commit(c *container.Container, tag string, changes image.Changes) (string, error) {
	opts, err := json.Marshal(changes)
	if err != nil {
		return "", err
	}
	if c.State.Status == container.Running {
		if err := Pause(c); err == nil {
			defer Unpause(c)
		}
	}
	cmd := exec.Command("/proc/self/exe", NSCommand, "commit", c.ID, string(opts))
	cmd.Stderr = os.Stderr
	var out strings.Builder
	cmd.Stdout = &out
	ready, err := spawn(cmd, nil)
	if err != nil {
		return "", err
	}
	rerr := awaitReady(ready)
	if err := cmd.Wait(); err != nil && rerr == nil {
		rerr = err
	}
	if rerr != nil {
		return "", rerr
	}
	id := strings.TrimSpace(out.String())
	if tag != "" {
		return id, image.Tag(tag, id)
	}
	return id, nil
}

func commitUpper(id, opts string) (string, error) {
	var changes image.Changes
	if err := json.Unmarshal([]byte(opts), &changes); err != nil {
		return "", err
	}
	c, err := container.Load(id)
	if err != nil {
		return "", err
	}
	base, err := image.Get(c.Config.ImageID)
	if err != nil {
		return "", err
	}
	unlock, err := home.RLock("store")
	if err != nil {
		return "", err
	}
	defer unlock()

	st, err := image.Objects()
	if err != nil {
		return "", err
	}
	entries, err := layer.FromUpper(container.Dir(id, "upper"), st)
	if err != nil {
		return "", err
	}
	if len(entries) > 0 && entries[0].Path == "" {
		entries = entries[1:]
	}
	if err := st.Sync(); err != nil {
		return "", err
	}

	cfg := base.Config
	cfg.Env, cfg.User, cfg.WorkingDir = c.Config.Env, c.Config.User, c.Config.WorkDir
	for _, line := range changes.Lines {
		if err := image.ApplyChange(&cfg, line); err != nil {
			return "", err
		}
	}
	img, err := image.NewLocal(base, [][]layer.Entry{entries}, cfg)
	if err != nil {
		return "", err
	}
	img.History = image.Record(base.LayerHistory(), len(base.Layers), len(img.Layers), "kaiten commit "+c.Name)
	if changes.Author != "" || changes.Comment != "" {
		img.Author, img.Comment = changes.Author, changes.Comment
	}
	if err := image.Save(img); err != nil {
		return "", err
	}
	fmt.Println(img.ID)
	return img.ID, nil
}
