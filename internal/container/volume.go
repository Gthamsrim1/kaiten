// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package container

import (
	"errors"
	"os"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/events"
	"github.com/Gthamsrim1/kaiten/internal/home"
)

const (
	LabelProject = "kaiten.project"
	LabelCache   = "kaiten.cache"
)

type Volume struct {
	Name    string
	Created time.Time
	Labels  map[string]string `json:",omitempty"`
}

func volumeMeta(name string) string { return home.Path("volumes", name, "volume.json") }

func CreateVolume(name string, labels map[string]string) (bool, error) {
	if err := CheckVolumeName(name); err != nil {
		return false, err
	}
	if _, err := os.Stat(VolumeDir(name)); err == nil {
		if _, err := ReadVolume(name); errors.Is(err, os.ErrNotExist) && len(labels) > 0 {
			return false, home.WriteJSON(volumeMeta(name), Volume{Name: name, Created: time.Now(), Labels: labels})
		}
		return false, nil
	}
	if err := os.MkdirAll(VolumeDir(name), 0o755); err != nil {
		return false, err
	}
	if err := home.WriteJSON(volumeMeta(name), Volume{Name: name, Created: time.Now(), Labels: labels}); err != nil {
		return true, err
	}
	events.Record("volume", "create", name, events.With(labels, events.Named(name)))
	return true, nil
}

func ReadVolume(name string) (*Volume, error) {
	var v Volume
	if err := home.ReadJSON(volumeMeta(name), &v); err != nil {
		return nil, err
	}
	return &v, nil
}

func (v *Volume) Owned() bool {
	return v.Labels[LabelProject] != "" || v.Labels[LabelCache] != ""
}
