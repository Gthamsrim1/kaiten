// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package stack

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/progress"
	"github.com/Gthamsrim1/kaiten/internal/registry"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

func (s *Stack) Up(noCache bool) error {
	order, err := s.File.Order()
	if err != nil {
		return err
	}
	ports, err := s.ports()
	if err != nil {
		return err
	}
	if err := s.pullMissing(order); err != nil {
		return err
	}

	b := s.Builder(noCache)
	images := map[string]*image.Image{}
	for _, name := range order {
		svc := s.File.Services[name]
		if s.File.Images[svc.Image] != nil {
			img, err := b.Build(svc.Image)
			if err != nil {
				return fmt.Errorf("failed to solve: %w", err)
			}
			images[name] = img
		} else if images[name], err = image.Get(svc.Image); err != nil {
			return err
		}
	}

	board := progress.New(s.Out, progress.Compose, "Running")
	defer board.Stop()
	network := "pod"
	if _, err := exec.LookPath("pasta"); err != nil {
		network = "host"
		board.Printf("pasta not installed (apt install passt): services share the host network\n")
	} else if _, err := runtime.LoadPod(s.File.Name); err != nil {
		row := board.Add("Pod "+s.File.Name, "Creating")
		row.Start("Creating")
		if _, err := runtime.CreatePod(s.File.Name, ports, "pasta"); err != nil {
			row.Finish(progress.Failed, "Error")
			return fmt.Errorf("create pod: %w", err)
		}
		row.Finish(progress.Done, "Created")
	}
	s.createVolumes(board, order)

	rows := map[string]*progress.Row{}
	for _, name := range order {
		rows[name] = board.Add("Container "+s.File.Name+"-"+name, "")
	}
	existing := s.Containers()
	for _, name := range order {
		if err := s.upService(name, images[name], network, existing[name], rows[name]); err != nil {
			rows[name].Finish(progress.Failed, "Error")
			return err
		}
	}
	return nil
}

func (s *Stack) upService(name string, img *image.Image, network string, c *container.Container, row *progress.Row) error {
	svc := s.File.Services[name]
	cfg, err := s.config(name, svc, img, network)
	if err != nil {
		return fmt.Errorf("service %s: %w", name, err)
	}
	if c != nil && c.Config.Labels[labelHash] == cfg.Labels[labelHash] && c.State.Status == container.Running {
		row.Finish(progress.Done, "Running")
		return nil
	}
	verb := "Created"
	if c != nil {
		row.Start("Recreate")
		runtime.Stop(c, 10*time.Second)
		if err := runtime.Remove(container.Dir(c.ID)); err != nil {
			return err
		}
		verb = "Recreated"
	} else {
		row.Start("Creating")
	}
	if c, err = container.New(s.File.Name+"-"+name, cfg); err != nil {
		return err
	}
	row.Status(verb)
	row.Status("Starting")
	if _, err := runtime.Start(c, false); err != nil {
		return fmt.Errorf("service %s: %w", name, err)
	}
	if svc.Ready == "" {
		row.Finish(progress.Done, "Started")
		return nil
	}
	row.Status("Waiting")
	if err := s.waitReady(name, c, svc.Ready); err != nil {
		return err
	}
	row.Finish(progress.Done, "Healthy")
	return nil
}

func (s *Stack) pullMissing(order []string) error {
	var missing []string
	seen := map[string]bool{}
	for _, name := range order {
		ref := s.File.Services[name].Image
		if s.File.Images[ref] != nil || seen[ref] {
			continue
		}
		seen[ref] = true
		if _, err := image.Get(ref); err != nil {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	board := progress.New(s.Out, progress.Compose, "Pulling")
	defer board.Stop()
	for _, name := range missing {
		row := board.Add(name, "Pulling")
		row.Start("Pulling")
		if _, _, _, err := registry.PullWith(s.File.Services[name].Image, progress.NestedPull(board)); err != nil {
			row.Finish(progress.Failed, "Error")
			return fmt.Errorf("service %s: %w", name, err)
		}
		row.Finish(progress.Done, "Pulled")
	}
	return nil
}

func (s *Stack) createVolumes(board *progress.Board, order []string) {
	for _, name := range order {
		for _, v := range s.File.Services[name].Volumes {
			src, _, _ := strings.Cut(s.volumeSpec(v), ":")
			if strings.HasPrefix(src, "/") {
				continue
			}
			if _, err := os.Stat(container.VolumeDir(src)); err == nil {
				continue
			}
			os.MkdirAll(container.VolumeDir(src), 0o755)
			board.Add(fmt.Sprintf("Volume %q", src), "Created").Finish(progress.Done, "Created")
		}
	}
}

func (s *Stack) waitReady(name string, c *container.Container, check string) error {
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		c, err := container.Load(c.ID)
		if err != nil {
			return err
		}
		if c.State.Status != container.Running {
			return fmt.Errorf("service %s exited while waiting to be ready (see kaiten logs %s)", name, c.Name)
		}
		code, err := runtime.Exec(c, runtime.ExecOptions{Cmd: []string{"/bin/sh", "-c", check + " >/dev/null 2>&1"}})
		if err == nil && code == 0 {
			return nil
		}
		time.Sleep(time.Second)
	}
	return fmt.Errorf("service %s was not ready after 2 minutes: %s", name, check)
}

func (s *Stack) Stop() {
	board := progress.New(s.Out, progress.Compose, "Stopping")
	defer board.Stop()
	var wg sync.WaitGroup
	for _, c := range s.sorted() {
		row := board.Add("Container "+c.Name, "Stopping")
		row.Start("Stopping")
		wg.Add(1)
		go func() {
			defer wg.Done()
			runtime.Stop(c, time.Duration(c.Config.StopTimeout)*time.Second)
			row.Finish(progress.Done, "Stopped")
		}()
	}
	wg.Wait()
}

func (s *Stack) Down(volumes bool) error {
	board := progress.New(s.Out, progress.Compose, "Running")
	defer board.Stop()
	var wg sync.WaitGroup
	errs := make(chan error, len(s.Containers()))
	for _, c := range s.sorted() {
		row := board.Add("Container "+c.Name, "Stopping")
		row.Start("Stopping")
		wg.Add(1)
		go func() {
			defer wg.Done()
			runtime.Stop(c, time.Duration(c.Config.StopTimeout)*time.Second)
			row.Status("Removing")
			if err := runtime.Remove(container.Dir(c.ID)); err != nil {
				row.Finish(progress.Failed, "Error")
				errs <- err
				return
			}
			row.Finish(progress.Done, "Removed")
		}()
	}
	wg.Wait()
	close(errs)
	if err := <-errs; err != nil {
		return err
	}
	if _, err := runtime.LoadPod(s.File.Name); err == nil {
		row := board.Add("Pod "+s.File.Name, "Removing")
		row.Start("Removing")
		runtime.RemovePod(s.File.Name)
		row.Finish(progress.Done, "Removed")
	}
	if volumes {
		seen := map[string]bool{}
		for _, svc := range s.File.Services {
			for _, v := range svc.Volumes {
				src, _, _ := strings.Cut(s.volumeSpec(v), ":")
				if strings.HasPrefix(src, "/") || seen[src] {
					continue
				}
				seen[src] = true
				if _, err := os.Stat(container.VolumeDir(src)); err != nil {
					continue
				}
				row := board.Add(fmt.Sprintf("Volume %s", src), "Removing")
				row.Start("Removing")
				runtime.Remove(filepath.Dir(container.VolumeDir(src)))
				row.Finish(progress.Done, "Removed")
			}
		}
	}
	return nil
}

func (s *Stack) sorted() []*container.Container {
	order, _ := s.File.Order()
	all := s.Containers()
	var out []*container.Container
	for i := len(order) - 1; i >= 0; i-- {
		if c := all[order[i]]; c != nil {
			out = append(out, c)
			delete(all, order[i])
		}
	}
	for _, c := range all {
		out = append(out, c)
	}
	return out
}

func (s *Stack) volumeSpec(v string) string {
	src, rest, _ := strings.Cut(v, ":")
	if strings.HasPrefix(src, "/") || strings.HasPrefix(src, ".") || strings.HasPrefix(src, "~") {
		return s.path(src) + ":" + rest
	}
	return s.File.Name + "_" + src + ":" + rest
}

func (s *Stack) path(p string) string {
	if filepath.IsAbs(p) || strings.HasPrefix(p, "~") {
		return p
	}
	return filepath.Join(s.File.Dir, p)
}
