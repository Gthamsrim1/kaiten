// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package container

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
)

var ErrNotFound = errors.New("no such container")

func Dir(id string, parts ...string) string {
	return home.Path(append([]string{"containers", id}, parts...)...)
}

func VolumeDir(name string) string { return home.Path("volumes", name, "_data") }

var volumeName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

func CheckVolumeName(name string) error {
	if !volumeName.MatchString(name) {
		return fmt.Errorf("invalid volume name %q: use letters, digits, '_', '.' and '-', starting with a letter or digit", name)
	}
	return nil
}

func IsBindSource(src string) bool {
	return strings.HasPrefix(src, "/") || strings.HasPrefix(src, ".") || strings.HasPrefix(src, "~")
}

func New(name string, cfg Config) (*Container, error) {
	unlock, err := home.Lock("containers")
	if err != nil {
		return nil, err
	}
	defer unlock()

	all, err := List()
	if err != nil {
		return nil, err
	}
	taken := map[string]bool{}
	for _, c := range all {
		taken[c.Name] = true
	}
	if cfg.ImageID != "" && !image.Exists(cfg.ImageID) {
		return nil, fmt.Errorf("image %s was removed", cfg.Image)
	}
	if name == "" {
		name = randomName(taken)
	} else if taken[name] {
		return nil, fmt.Errorf("container name %q is already in use", name)
	}

	var b [32]byte
	rand.Read(b[:])
	c := &Container{ID: hex.EncodeToString(b[:]), Name: name, Created: time.Now(), Config: cfg}
	if c.Config.Hostname == "" {
		c.Config.Hostname = c.ShortID()
	}
	c.State.Status = Created

	for _, d := range []string{"upper", "work", "lower", "rootfs"} {
		if err := os.MkdirAll(Dir(c.ID, d), 0o755); err != nil {
			return nil, err
		}
	}
	if err := Save(c); err != nil {
		return nil, err
	}
	if err := SaveState(c.ID, c.State); err != nil {
		return nil, err
	}
	c.Event("create")
	return c, nil
}

func Save(c *Container) error { return home.WriteJSON(Dir(c.ID, "config.json"), c) }

func SaveState(id string, s State) error { return home.WriteJSON(Dir(id, "state.json"), s) }

func Load(id string) (*Container, error) {
	var c Container
	if err := home.ReadJSON(Dir(id, "config.json"), &c); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: %s", ErrNotFound, id)
		}
		return nil, err
	}
	_ = home.ReadJSON(Dir(id, "state.json"), &c.State)
	refresh(&c)
	if c.State.Status == Running && c.Config.Healthcheck != nil {
		var h Health
		if home.ReadJSON(Dir(id, "health.json"), &h) == nil {
			c.State.Health = &h
		}
	}
	return &c, nil
}

func List() ([]*Container, error) {
	paths, _ := filepath.Glob(home.Path("containers", "*", "config.json"))
	out := make([]*Container, 0, len(paths))
	for _, p := range paths {
		c, err := Load(filepath.Base(filepath.Dir(p)))
		if err != nil {
			continue
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	return out, nil
}

func Rename(id, name string) error {
	unlock, err := home.Lock("containers")
	if err != nil {
		return err
	}
	defer unlock()
	if _, err := Find(name); err == nil {
		return fmt.Errorf("container name %q is already in use", name)
	}
	c, err := Load(id)
	if err != nil {
		return err
	}
	old := c.Name
	c.Name = name
	if err := Save(c); err != nil {
		return err
	}
	c.Event("rename", "oldName", old)
	return nil
}

func WithLock(fn func() error) error {
	unlock, err := home.Lock("containers")
	if err != nil {
		return err
	}
	defer unlock()
	return fn()
}

func Find(s string) (*Container, error) {
	all, err := List()
	if err != nil {
		return nil, err
	}
	var match []*Container
	for _, c := range all {
		if c.Name == s || c.ID == s {
			return c, nil
		}
		if strings.HasPrefix(c.ID, s) {
			match = append(match, c)
		}
	}
	switch len(match) {
	case 0:
		return nil, fmt.Errorf("%w: %s", ErrNotFound, s)
	case 1:
		return match[0], nil
	}
	return nil, fmt.Errorf("container prefix %q is ambiguous", s)
}
