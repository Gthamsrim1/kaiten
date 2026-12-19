// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package snapshot

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

const BeforeRestore = "before-restore"

type Snapshot struct {
	Volume  string
	Name    string
	Created time.Time
	Size    int64
	Meta    container.Volume
}

func Dir() string { return home.Path("snapshots") }

func chunks() string { return home.Path("snapshots", "chunks") }

func path(volume, name, ext string) string {
	return home.Path("snapshots", "volumes", volume, name+ext)
}

func List() []Snapshot {
	var out []Snapshot
	paths, _ := filepath.Glob(path("*", "*", ".json"))
	for _, p := range paths {
		var s Snapshot
		if home.ReadJSON(p, &s) == nil {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Volume != out[j].Volume {
			return out[i].Volume < out[j].Volume
		}
		return out[i].Created.After(out[j].Created)
	})
	return out
}

func Find(volume, name string) (Snapshot, error) {
	for _, s := range List() {
		if s.Volume == volume && (s.Name == name || name == "" && s.Name != BeforeRestore) {
			return s, nil
		}
	}
	if name == "" {
		return Snapshot{}, fmt.Errorf("volume %s has no snapshots", volume)
	}
	return Snapshot{}, fmt.Errorf("volume %s has no snapshot named %s", volume, name)
}

func Take(volume, name string) (s Snapshot, added int64, err error) {
	if err := check(volume, name); err != nil {
		return s, 0, err
	}
	if name == BeforeRestore {
		return s, 0, fmt.Errorf("the name %s is reserved", name)
	}
	unlock, err := home.Lock("snapshots")
	if err != nil {
		return s, 0, err
	}
	defer unlock()
	if _, err := Find(volume, name); err == nil {
		return s, 0, fmt.Errorf("volume %s already has a snapshot named %s", volume, name)
	}
	return take(volume, name)
}

func check(volume, name string) error {
	if err := container.CheckVolumeName(volume); err != nil {
		return err
	}
	if container.CheckVolumeName(name) != nil {
		return fmt.Errorf("invalid snapshot name %q", name)
	}
	if _, err := os.Stat(container.VolumeDir(volume)); err != nil {
		return fmt.Errorf("no such volume: %s", volume)
	}
	return nil
}

func take(volume, name string) (s Snapshot, added int64, err error) {
	st, err := cas.Open(chunks())
	if err != nil {
		return s, 0, err
	}
	before, _ := st.Usage()
	file := path(volume, name, ".layer")
	if err := runtime.InNamespace("snapshot", container.VolumeDir(volume), file, chunks()); err != nil {
		return s, 0, err
	}
	entries, err := layer.Load(file)
	if err != nil {
		return s, 0, err
	}
	s = Snapshot{Volume: volume, Name: name, Created: time.Now(), Size: layer.Size(entries)}
	if v, err := container.ReadVolume(volume); err == nil {
		s.Meta = *v
	}
	after, _ := st.Usage()
	return s, after - before, home.WriteJSON(path(volume, name, ".json"), s)
}

func Restore(volume, name string) (Snapshot, bool, error) {
	if err := container.CheckVolumeName(volume); err != nil {
		return Snapshot{}, false, err
	}
	unlock, err := home.Lock("snapshots")
	if err != nil {
		return Snapshot{}, false, err
	}
	defer unlock()
	s, err := Find(volume, name)
	if err != nil {
		return s, false, err
	}
	work := home.Path("snapshots", "restoring")
	if err := runtime.Remove(work); err != nil {
		return s, false, err
	}
	defer runtime.Remove(work)
	fresh, old, live := filepath.Join(work, "new"), filepath.Join(work, "old"), home.Path("volumes", volume)
	if err := os.MkdirAll(fresh, 0o755); err != nil {
		return s, false, err
	}
	if err := runtime.InNamespace("restore", path(volume, s.Name, ".layer"), filepath.Join(fresh, "_data"), chunks()); err != nil {
		return s, false, err
	}
	meta := s.Meta
	if meta.Name == "" {
		meta = container.Volume{Name: volume, Created: s.Created}
	}
	if err := home.WriteJSON(filepath.Join(fresh, "volume.json"), meta); err != nil {
		return s, false, err
	}
	replaced := true
	if _, err := os.Stat(container.VolumeDir(volume)); errors.Is(err, os.ErrNotExist) {
		replaced = false
	} else if _, _, err := take(volume, BeforeRestore); err != nil {
		return s, false, fmt.Errorf("save the current data first: %w", err)
	}
	if err := os.Rename(live, old); err != nil && !errors.Is(err, os.ErrNotExist) {
		return s, false, err
	}
	if err := os.MkdirAll(filepath.Dir(live), 0o755); err != nil {
		return s, false, err
	}
	if err := os.Rename(fresh, live); err != nil {
		return s, false, errors.Join(err, os.Rename(old, live))
	}
	return s, replaced, nil
}

func Remove(volume, name string) (int64, error) {
	unlock, err := home.Lock("snapshots")
	if err != nil {
		return 0, err
	}
	defer unlock()
	s, err := Find(volume, name)
	if err != nil {
		return 0, err
	}
	if err := os.Remove(path(s.Volume, s.Name, ".json")); err != nil {
		return 0, err
	}
	return collect()
}

func collect() (int64, error) {
	st, err := cas.Open(chunks())
	if err != nil {
		return 0, err
	}
	used, keep := map[[32]byte]bool{}, map[string]bool{}
	metas, _ := filepath.Glob(path("*", "*", ".json"))
	for _, m := range metas {
		file := m[:len(m)-len(".json")] + ".layer"
		entries, err := layer.Load(file)
		if err != nil {
			return 0, fmt.Errorf("%s: %w; nothing was cleaned up", file, err)
		}
		keep[file] = true
		for _, e := range entries {
			for _, c := range e.Chunks {
				used[c.Hash] = true
			}
		}
	}
	layers, _ := filepath.Glob(path("*", "*", ".layer"))
	for _, file := range layers {
		if !keep[file] {
			os.Remove(file)
			os.Remove(filepath.Dir(file))
		}
	}
	unused := map[[32]byte]int64{}
	if err := st.Walk(func(h [32]byte, size int64) error {
		if !used[h] {
			unused[h] = size
		}
		return nil
	}); err != nil {
		return 0, err
	}
	_, freed := st.Prune(unused)
	_, temp := st.RemoveTemp()
	return freed + temp, nil
}
