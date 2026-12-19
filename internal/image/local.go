// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package image

import (
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"encoding/json"
	goruntime "runtime"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/layer"
)

func LayerDigest(entries []layer.Entry) string {
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(entries); err != nil {
		return ""
	}
	sum := sha256.Sum256(buf.Bytes())
	return "sha256:" + hex.EncodeToString(sum[:])
}

func SaveLayer(entries []layer.Entry) (string, error) {
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(entries); err != nil {
		return "", err
	}
	sum := sha256.Sum256(buf.Bytes())
	digest := "sha256:" + hex.EncodeToString(sum[:])
	if HasLayer(digest) {
		return digest, nil
	}
	return digest, layer.Save(LayerPath(digest), entries)
}

func NewLocal(base *Image, layers [][]layer.Entry, cfg Config) (*Image, error) {
	return NewFor(goruntime.GOARCH, base, layers, cfg)
}

func NewFor(arch string, base *Image, layers [][]layer.Entry, cfg Config) (*Image, error) {
	var digests []string
	var size int64
	if base != nil {
		digests = append(digests, base.Layers...)
		size = base.Size
	}
	for _, entries := range layers {
		d, err := SaveLayer(entries)
		if err != nil {
			return nil, err
		}
		digests = append(digests, d)
		size += layer.Size(entries)
	}
	if base != nil {
		arch = base.Architecture
	}
	return FromLayers(digests, size, arch, cfg)
}

func FromLayers(digests []string, size int64, arch string, cfg Config) (*Image, error) {
	img := &Image{Created: time.Now().UTC(), Architecture: arch, OS: "linux", Config: cfg,
		Layers: digests, Size: size}
	foreign := arch
	if arch == goruntime.GOARCH {
		foreign = ""
	}
	id, err := json.Marshal(struct {
		Layers       []string
		Config       Config
		Architecture string `json:",omitempty"`
	}{img.Layers, cfg, foreign})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(id)
	img.ID = "sha256:" + hex.EncodeToString(sum[:])
	if existing, err := load(img.ID); err == nil {
		return existing, nil
	}
	return img, Save(img)
}
