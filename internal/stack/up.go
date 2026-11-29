// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package stack

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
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

	network := "pod"
	if _, err := exec.LookPath("pasta"); err != nil {
		network = "host"
		fmt.Fprintln(s.Out, "pasta not installed (apt install passt): services share the host network")
	} else if _, err := runtime.CreatePod(s.File.Name, ports, "pasta"); err != nil {
		return fmt.Errorf("create pod: %w", err)
	}

	b := s.Builder(noCache)
	existing := s.Containers()
	for _, name := range order {
		svc := s.File.Services[name]
		img, err := s.image(svc, b)
		if err != nil {
			return fmt.Errorf("service %s: %w", name, err)
		}
		cfg, err := s.config(name, svc, img, network)
		if err != nil {
			return fmt.Errorf("service %s: %w", name, err)
		}

		c := existing[name]
		if c != nil && c.Config.Labels[labelHash] == cfg.Labels[labelHash] && c.State.Status == container.Running {
			fmt.Fprintf(s.Out, " ✔ %s  up to date\n", name)
			continue
		}
		if c != nil {
			runtime.Stop(c, 10*time.Second)
			if err := runtime.Remove(container.Dir(c.ID)); err != nil {
				return err
			}
		}
		if c, err = container.New(s.File.Name+"-"+name, cfg); err != nil {
			return err
		}
		if _, err := runtime.Start(c, false); err != nil {
			return fmt.Errorf("service %s: %w", name, err)
		}
		fmt.Fprintf(s.Out, " ✔ %s  started\n", name)
		if svc.Ready != "" {
			if err := s.waitReady(name, c, svc.Ready); err != nil {
				return err
			}
		}
	}
	return nil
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
			fmt.Fprintf(s.Out, " ✔ %s  ready\n", name)
			return nil
		}
		time.Sleep(time.Second)
	}
	return fmt.Errorf("service %s was not ready after 2 minutes: %s", name, check)
}

func (s *Stack) Down(volumes bool) error {
	for name, c := range s.Containers() {
		runtime.Stop(c, time.Duration(c.Config.StopTimeout)*time.Second)
		if err := runtime.Remove(container.Dir(c.ID)); err != nil {
			return err
		}
		fmt.Fprintf(s.Out, " ✔ %s  removed\n", name)
	}
	runtime.RemovePod(s.File.Name)
	if volumes {
		for _, svc := range s.File.Services {
			for _, v := range svc.Volumes {
				src, _, _ := strings.Cut(s.volumeSpec(v), ":")
				if !strings.HasPrefix(src, "/") {
					runtime.Remove(filepath.Dir(container.VolumeDir(src)))
				}
			}
		}
	}
	return nil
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
