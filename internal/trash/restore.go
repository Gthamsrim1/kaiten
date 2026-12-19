// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package trash

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/events"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

func Restore(it Item) error {
	return container.WithLock(func() error {
		to := home.Path("volumes", it.Name)
		if it.Kind == "container" {
			to = container.Dir(it.Container.ID)
			list, err := container.List()
			if err != nil {
				return err
			}
			for _, c := range list {
				if c.Name == it.Name {
					return fmt.Errorf("there is a new container named %s: rename or remove it first", it.Name)
				}
			}
			if cfg := it.Container.Config; cfg.ImageID != "" && !image.Exists(cfg.ImageID) {
				return fmt.Errorf("container %s needs the exact image it was made from, and %s (%s) was removed", it.Name, cfg.Image, image.ShortID(cfg.ImageID))
			}
		} else if _, err := os.Stat(to); err == nil {
			return fmt.Errorf("there is a new volume named %s: remove it first", it.Name)
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if err := os.Rename(it.Dir, to); err != nil {
			return err
		}
		if it.Kind == "container" {
			it.Container.Event("restore")
		} else {
			events.Record("volume", "restore", it.Name, events.Named(it.Name))
		}
		batch := filepath.Dir(filepath.Dir(it.Dir))
		left, _ := filepath.Glob(filepath.Join(batch, "*", "*"))
		if len(left) == 0 {
			return runtime.Remove(batch)
		}
		return nil
	})
}
