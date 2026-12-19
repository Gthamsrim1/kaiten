// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package image

import (
	"errors"
	"os"
	"sort"

	"github.com/Gthamsrim1/kaiten/internal/events"
	"github.com/Gthamsrim1/kaiten/internal/home"
)

func tagsPath() string { return home.Path("tags.json") }

func Tags() (map[string]string, error) {
	tags := map[string]string{}
	err := home.ReadJSON(tagsPath(), &tags)
	if errors.Is(err, os.ErrNotExist) {
		return tags, nil
	}
	return tags, err
}

func TagsOf(id string) []string {
	tags, _ := Tags()
	var out []string
	for name, target := range tags {
		if target == id {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func Tag(name, id string) error {
	r, err := ParseRef(name)
	if err != nil {
		return err
	}
	if err := updateTags(func(tags map[string]string) { tags[r.Name()] = id }); err != nil {
		return err
	}
	events.Record("image", "tag", id, events.Named(r.Name()))
	return nil
}

func Untag(name string) (string, error) {
	r, err := ParseRef(name)
	if err != nil {
		return "", err
	}
	var id string
	err = updateTags(func(tags map[string]string) {
		id = tags[r.Name()]
		delete(tags, r.Name())
	})
	if err == nil && id == "" {
		err = ErrNotFound
	}
	if err == nil {
		events.Record("image", "untag", id, events.Named(r.Name()))
	}
	return id, err
}

func updateTags(fn func(map[string]string)) error {
	unlock, err := home.Lock("tags")
	if err != nil {
		return err
	}
	defer unlock()

	tags, err := Tags()
	if err != nil {
		return err
	}
	fn(tags)
	return home.WriteJSON(tagsPath(), tags)
}
