// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package image

import (
	"errors"

	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/platform"
)

func platformIndex() string { return home.Path("platforms.json") }

func RememberPlatform(name string, p platform.Platform, id string) error {
	unlock, err := home.Lock("platforms")
	if err != nil {
		return err
	}
	defer unlock()
	index := map[string]string{}
	home.ReadJSON(platformIndex(), &index)
	index[name+" "+p.String()] = id
	return home.WriteJSON(platformIndex(), index)
}

func GetPlatform(name string, p platform.Platform) (*Image, error) {
	img, err := Get(name)
	if err == nil && img.Architecture == p.Arch && p.Variant == "" {
		return img, nil
	}
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	r, err := ParseRef(name)
	if err != nil {
		return nil, err
	}
	index := map[string]string{}
	home.ReadJSON(platformIndex(), &index)
	id := index[r.Name()+" "+p.String()]
	if id == "" {
		return nil, ErrNotFound
	}
	return load(id)
}
