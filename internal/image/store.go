// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package image

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/events"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/layer"
)

var ErrNotFound = errors.New("no such image")

func Objects() (*cas.Store, error) { return cas.Open(home.Path("objects")) }

func NewBudget() (*layer.Budget, error) { return layer.NewBudget(home.Path()) }

func LayerPath(digest string) string {
	return home.Path("layers", hexOf(digest)+".layer")
}

func HasLayer(digest string) bool {
	_, err := os.Stat(LayerPath(digest))
	return err == nil
}

func Save(img *Image) error {
	return home.WriteJSON(home.Path("images", hexOf(img.ID)+".json"), img)
}

func List() ([]*Image, error) {
	paths, _ := filepath.Glob(home.Path("images", "*.json"))
	var out []*Image
	for _, p := range paths {
		var img Image
		if err := home.ReadJSON(p, &img); err != nil {
			return nil, fmt.Errorf("%s: %w (run `kaiten system check --repair`)", p, err)
		}
		out = append(out, &img)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	return out, nil
}

func Get(s string) (*Image, error) {
	if r, err := ParseRef(s); err == nil {
		tags, err := Tags()
		if err != nil {
			return nil, err
		}
		if id, ok := tags[r.Name()]; ok {
			return load(id)
		}
	}

	prefix := strings.TrimPrefix(s, "sha256:")
	if len(prefix) < 4 || strings.Trim(prefix, "0123456789abcdef") != "" {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, s)
	}
	paths, _ := filepath.Glob(home.Path("images", prefix+"*.json"))
	switch len(paths) {
	case 0:
		return nil, fmt.Errorf("%w: %s", ErrNotFound, s)
	case 1:
		return load(strings.TrimSuffix(filepath.Base(paths[0]), ".json"))
	}
	return nil, fmt.Errorf("image ID prefix %q is ambiguous", s)
}

func load(id string) (*Image, error) {
	var img Image
	err := home.ReadJSON(home.Path("images", hexOf(id)+".json"), &img)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	return &img, err
}

func Exists(id string) bool {
	_, err := os.Stat(home.Path("images", hexOf(id)+".json"))
	return err == nil
}

func Remove(id string) error {
	img, _ := load(id)
	if err := os.Remove(home.Path("images", hexOf(id)+".json")); err != nil {
		return err
	}
	if img != nil && !img.Intermediate {
		events.Record("image", "delete", img.ID, events.Named(img.ID))
	}
	return nil
}

func Tree(img *Image) (*layer.Node, error) {
	stack := make([][]layer.Entry, 0, len(img.Layers))
	for _, d := range img.Layers {
		entries, err := loadLayer(d)
		if err != nil {
			return nil, fmt.Errorf("layer %s: %w", ShortID(d), err)
		}
		stack = append(stack, entries)
	}
	return layer.Merge(stack...), nil
}
