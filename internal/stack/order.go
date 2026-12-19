// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package stack

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/progress"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
	"github.com/Gthamsrim1/kaiten/internal/trash"
)

func (s *Stack) levels() ([][]string, error) {
	order, err := s.File.Order()
	if err != nil {
		return nil, err
	}
	depth := map[string]int{}
	var out [][]string
	for _, n := range order {
		d := 0
		for _, dep := range s.File.Services[n].After {
			d = max(d, depth[dep]+1)
		}
		depth[n] = d
		for len(out) <= d {
			out = append(out, nil)
		}
		out[d] = append(out[d], n)
	}
	return out, nil
}

func eachParallel(names []string, fn func(name string) error) error {
	var wg sync.WaitGroup
	errs := make([]error, len(names))
	for i, n := range names {
		wg.Go(func() { errs[i] = fn(n) })
	}
	wg.Wait()
	return errors.Join(errs...)
}

func (s *Stack) orphans() []*container.Container {
	var out []*container.Container
	for svc, c := range s.Containers() {
		if s.File.Services[svc] == nil {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (s *Stack) handleOrphans(board *progress.Board) {
	orphans := s.orphans()
	if len(orphans) == 0 {
		return
	}
	if !s.RemoveOrphans {
		names := make([]string, len(orphans))
		for i, c := range orphans {
			names[i] = c.Name
		}
		board.Printf("  found orphan containers (%s) of services no longer in the project file; up --remove-orphans removes them\n", strings.Join(names, ", "))
		return
	}
	for _, c := range orphans {
		row := board.Add(c.Config.Labels[labelService], "")
		row.Start("removing orphan")
		runtime.Stop(c, time.Duration(c.Config.StopTimeout)*time.Second)
		if err := trash.Put(container.Dir(c.ID)); err != nil {
			row.Finish(progress.Failed, err.Error())
			continue
		}
		row.Finish(progress.Done, "orphan removed")
	}
}

func upSummary(levels [][]string, state map[string]string) []string {
	groups := map[string][]string{}
	for _, level := range levels {
		for _, n := range level {
			st := state[n]
			if st == "" {
				st = "not started"
			}
			groups[st] = append(groups[st], n)
		}
	}
	var out []string
	for _, st := range []string{"up", "failed", "not started"} {
		if len(groups[st]) > 0 {
			out = append(out, fmt.Sprintf("   %-12s %s", st, strings.Join(groups[st], ", ")))
		}
	}
	return out
}
