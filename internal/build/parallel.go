// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"errors"
	"fmt"

	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/project"
)

var errCancelled = errors.New("cancelled because another step failed")

type job struct {
	done   chan struct{}
	img    *image.Image
	cached bool
	err    error
}

func (b *Builder) once(key string, fn func() (*image.Image, bool, error)) (*image.Image, bool, error) {
	b.mu.Lock()
	if b.jobs == nil {
		b.jobs = map[string]*job{}
	}
	if j, ok := b.jobs[key]; ok {
		b.mu.Unlock()
		<-j.done
		return j.img, j.err == nil, j.err
	}
	j := &job{done: make(chan struct{})}
	b.jobs[key] = j
	b.mu.Unlock()
	j.img, j.cached, j.err = fn()
	if j.err != nil {
		b.cancel()
	}
	close(j.done)
	return j.img, j.cached, j.err
}

func (b *Builder) start(name string) {
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		b.nested(name)
	}()
}

func (b *Builder) cancel() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.abort != nil && !b.aborted {
		b.aborted = true
		close(b.abort)
	}
}

func (b *Builder) cancelled() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.aborted
}

func (b *Builder) recipe(name string) *project.Recipe {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.Recipes[name]
}

func (b *Builder) setRecipe(name string, r *project.Recipe) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.Recipes[name] = r
}

func (b *Builder) deps(r *project.Recipe) []string {
	var out []string
	if b.recipe(r.From) != nil {
		out = append(out, r.From)
	}
	for _, s := range r.Steps {
		if m := fromFlag.FindStringSubmatch(s.Copy); m != nil && b.recipe(m[1]) != nil {
			out = append(out, m[1])
		}
	}
	return out
}

func (b *Builder) checkCycles(name string) error {
	state := map[string]int{}
	var visit func(n string, path []string) error
	visit = func(n string, path []string) error {
		switch state[n] {
		case 1:
			return fmt.Errorf("image recipes depend on each other in a loop: %v", append(path, n))
		case 2:
			return nil
		}
		state[n] = 1
		if r := b.recipe(n); r != nil {
			for _, d := range b.deps(r) {
				if err := visit(d, append(path, n)); err != nil {
					return err
				}
			}
		}
		state[n] = 2
		return nil
	}
	return visit(name, nil)
}
