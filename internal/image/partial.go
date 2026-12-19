// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package image

import (
	"bytes"
	"encoding/gob"
	"errors"
	"os"
	"path/filepath"
	"syscall"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/layer"
)

type Pending struct {
	Source    string
	DiffID    string
	Size      int64
	MediaType string
	Split     []byte
}

var FinishLayer func(digest string) error

func PartialPath(digest string) string { return home.Path("layers", hexOf(digest)+".partial") }

func pendingPath(digest string) string { return home.Path("layers", hexOf(digest)+".pending") }

func IsPartial(digest string) bool {
	if HasLayer(digest) {
		return false
	}
	_, err := os.Stat(PartialPath(digest))
	return err == nil
}

func PartialLayers(img *Image) []string {
	var out []string
	for _, d := range img.Layers {
		if IsPartial(d) {
			out = append(out, d)
		}
	}
	return out
}

func SavePartial(digest string, entries []layer.Entry, p Pending) error {
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(p); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(pendingPath(digest)), 0o755); err != nil {
		return err
	}
	if err := home.WriteFile(pendingPath(digest), cas.Compress(buf.Bytes()), 0o644); err != nil {
		return err
	}
	return layer.Save(PartialPath(digest), entries)
}

func LoadPending(digest string) (Pending, error) {
	var p Pending
	raw, err := os.ReadFile(pendingPath(digest))
	if err != nil {
		return p, err
	}
	data, err := cas.Decompress(raw)
	if err == nil {
		err = gob.NewDecoder(bytes.NewReader(data)).Decode(&p)
	}
	return p, err
}

func CompleteLayer(digest string, entries []layer.Entry, p Pending) error {
	if err := layer.Save(LayerPath(digest), entries); err != nil {
		return err
	}
	RememberPulled(digest, p.DiffID, p.Size, p.Source, p.MediaType)
	RememberDiffID(p.DiffID, digest)
	DropPartial(digest)
	return nil
}

func DropPartial(digest string) {
	os.Remove(PartialPath(digest))
	os.Remove(pendingPath(digest))
}

func Complete(img *Image) error {
	for _, d := range PartialLayers(img) {
		if FinishLayer == nil {
			return errors.New("image " + ShortID(img.ID) + " is still being pulled")
		}
		if err := FinishLayer(d); err != nil {
			return err
		}
	}
	return nil
}

func CompleteBeforeJoin(id string, routed bool) error {
	img, err := Get(id)
	if err != nil || FinishLayer == nil {
		return nil
	}
	for _, d := range PartialLayers(img) {
		if p, err := LoadPending(d); !routed || err == nil && OnLoopback(p.Source) {
			if err := FinishLayer(d); err != nil {
				return err
			}
		}
	}
	return nil
}

func loadLayer(digest string) ([]layer.Entry, error) {
	entries, err := layer.Load(LayerPath(digest))
	if errors.Is(err, os.ErrNotExist) {
		if partial, perr := layer.Load(PartialPath(digest)); perr == nil {
			return partial, nil
		}
	}
	return entries, err
}

func StagingPath(digest string) string { return home.Path("lazy", "files", hexOf(digest)) }

func pruneStaging() (freed int64) {
	paths, _ := filepath.Glob(home.Path("lazy", "files", "*"))
	if len(paths) == 0 {
		return 0
	}
	wanted := map[string]bool{}
	partials, _ := filepath.Glob(home.Path("layers", "*.partial"))
	for _, p := range partials {
		entries, err := layer.Load(p)
		if err != nil {
			return 0
		}
		for _, e := range entries {
			if e.Remote != nil {
				wanted[filepath.Base(StagingPath(e.Remote.Digest))] = true
			}
		}
	}
	for _, p := range paths {
		if wanted[filepath.Base(p)] {
			continue
		}
		var st syscall.Stat_t
		if syscall.Stat(p, &st) == nil && os.Remove(p) == nil {
			freed += st.Blocks * 512
		}
	}
	return freed
}
