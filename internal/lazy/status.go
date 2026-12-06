// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lazy

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/home"
)

const keepFinished = 10 * time.Minute

type Status struct {
	Image   string
	ID      string
	PID     int
	Total   int64
	Done    int64
	State   string
	Error   string `json:",omitempty"`
	Started time.Time
	Updated time.Time
}

func (s Status) Running() bool { return s.State == "pulling" || s.State == "storing" }

func statusPath(id string) string {
	return home.Path("lazy", "status", strings.TrimPrefix(id, "sha256:")+".json")
}

func (s *Status) save() {
	s.Updated = time.Now()
	os.MkdirAll(filepath.Dir(statusPath(s.ID)), 0o755)
	home.WriteJSON(statusPath(s.ID), s)
}

func Lookup(id string) (Status, bool) {
	var s Status
	return s, home.ReadJSON(statusPath(id), &s) == nil
}

func List() []Status {
	paths, _ := filepath.Glob(home.Path("lazy", "status", "*.json"))
	var out []Status
	for _, p := range paths {
		var s Status
		if home.ReadJSON(p, &s) != nil {
			continue
		}
		if s.Running() && !alive(s.PID) {
			s.State, s.Error = "failed", "the background pull stopped"
		}
		if !s.Running() && time.Since(s.Updated) > keepFinished {
			os.Remove(p)
			continue
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Started.After(out[j].Started) })
	return out
}

func alive(pid int) bool {
	data, err := os.ReadFile(filepath.Join("/proc", itoa(pid), "cmdline"))
	return err == nil && strings.Contains(string(data), FillCommand)
}
