// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package trash

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

const (
	Keep        = 24 * time.Hour
	minFreePart = 20
)

type Batch struct {
	ID      string
	Command string
	At      time.Time
	Items   []Item `json:"-"`
}

type Item struct {
	Kind, Name, Dir string
	Container       *container.Container
}

var current struct {
	sync.Mutex
	dir string
}

func Dir() string { return home.Path("trash") }

func Keeps() bool {
	var fs unix.Statfs_t
	return unix.Statfs(home.Dir(), &fs) != nil || fs.Bavail >= fs.Blocks/minFreePart
}

func Put(dir string) error {
	if !Keeps() {
		return runtime.Remove(dir)
	}
	if err := runtime.Mounted(dir); err != nil {
		return err
	}
	batch, err := open()
	if err != nil {
		return runtime.Remove(dir)
	}
	record := runtime.Removal(dir)
	to := filepath.Join(batch, filepath.Base(filepath.Dir(dir)), filepath.Base(dir))
	if os.MkdirAll(filepath.Dir(to), 0o755) != nil || os.Rename(dir, to) != nil {
		return runtime.Remove(dir)
	}
	record()
	return nil
}

func open() (string, error) {
	current.Lock()
	defer current.Unlock()
	if current.dir != "" {
		return current.dir, nil
	}
	var b [3]byte
	rand.Read(b[:])
	id := hex.EncodeToString(b[:])
	dir := filepath.Join(Dir(), id)
	if err := home.WriteJSON(filepath.Join(dir, "batch.json"), Batch{ID: id, Command: strings.Join(os.Args[1:], " "), At: time.Now()}); err != nil {
		return "", err
	}
	current.dir = dir
	return dir, nil
}

func Used() bool {
	current.Lock()
	defer current.Unlock()
	return current.dir != ""
}

func Expire() {
	entries, _ := os.ReadDir(Dir())
	if len(entries) == 0 {
		return
	}
	keeps := Keeps()
	for _, e := range entries {
		var b Batch
		if home.ReadJSON(filepath.Join(Dir(), e.Name(), "batch.json"), &b) != nil {
			if info, err := e.Info(); err == nil {
				b.At = info.ModTime()
			}
		}
		if !keeps || time.Since(b.At) > Keep {
			runtime.Remove(filepath.Join(Dir(), e.Name()))
		}
	}
}

func List() []Batch {
	var out []Batch
	paths, _ := filepath.Glob(filepath.Join(Dir(), "*", "batch.json"))
	for _, p := range paths {
		var b Batch
		if home.ReadJSON(p, &b) != nil {
			continue
		}
		dirs, _ := filepath.Glob(filepath.Join(filepath.Dir(p), "volumes", "*"))
		for _, d := range dirs {
			b.Items = append(b.Items, Item{Kind: "volume", Name: filepath.Base(d), Dir: d})
		}
		dirs, _ = filepath.Glob(filepath.Join(filepath.Dir(p), "containers", "*"))
		for _, d := range dirs {
			var c container.Container
			if home.ReadJSON(filepath.Join(d, "config.json"), &c) == nil {
				b.Items = append(b.Items, Item{Kind: "container", Name: c.Name, Dir: d, Container: &c})
			}
		}
		if len(b.Items) > 0 {
			out = append(out, b)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out
}
