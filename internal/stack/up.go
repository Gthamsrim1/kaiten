// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package stack

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/progress"
	"github.com/Gthamsrim1/kaiten/internal/project"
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

	board := progress.New(s.Out, progress.Compose, "up "+s.File.Name)
	start := time.Now()
	network := "pod"
	if _, err := exec.LookPath("pasta"); err != nil {
		network = "host"
		board.Printf("  pasta is not installed (apt install passt): services share the host network\n")
	} else if _, err := runtime.LoadPod(s.File.Name); err != nil {
		row := board.Add("pod", "")
		row.Start("creating")
		if _, err := runtime.CreatePod(s.File.Name, ports, "pasta"); err != nil {
			row.Finish(progress.Failed, "failed")
			board.Done(false, "could not create the pod for "+s.File.Name)
			board.Stop()
			return fmt.Errorf("create pod: %w", err)
		}
		row.Info(s.File.Name)
		row.Finish(progress.Done, "created")
	} else if p, err := runtime.LoadPod(s.File.Name); err == nil {
		why, err := runtime.RepairPod(p, ports)
		if err != nil {
			board.Add("pod", "").Finish(progress.Failed, "failed")
			board.Done(false, "could not restart the network of "+s.File.Name)
			board.Stop()
			return fmt.Errorf("restart pod network: %w", err)
		}
		if why != "" {
			row := board.Add("pod", "")
			row.Info(s.File.Name)
			row.Finish(progress.Done, why)
		}
	}
	s.createVolumes(board, order)

	rows := map[string]*progress.Row{}
	for _, name := range order {
		rows[name] = board.Add(name, "")
	}
	existing := s.Containers()
	for _, name := range order {
		if err := s.upService(name, images[name], network, existing[name], rows[name]); err != nil {
			rows[name].Finish(progress.Failed, "failed")
			board.Done(false, s.File.Name+" did not come up: "+err.Error())
			board.Stop()
			return err
		}
	}
	board.Done(true, fmt.Sprintf("%s is up · %d services · %s", s.File.Name, len(order), progress.Seconds(time.Since(start))), s.endpoints(order)...)
	board.Stop()
	return nil
}

func (s *Stack) upService(name string, img *image.Image, network string, c *container.Container, row *progress.Row) error {
	svc := s.File.Services[name]
	cfg, err := s.config(name, svc, img, network)
	if err != nil {
		return fmt.Errorf("service %s: %w", name, err)
	}
	if c != nil && c.Config.Labels[labelHash] == cfg.Labels[labelHash] && c.State.Status == container.Running {
		row.Info(portInfo(cfg.Ports))
		row.Finish(progress.Cached, "unchanged")
		return nil
	}
	verb := "created"
	if c != nil {
		row.Start("recreating")
		runtime.Stop(c, 10*time.Second)
		if err := runtime.Remove(container.Dir(c.ID)); err != nil {
			return err
		}
		verb = "recreated"
	} else {
		row.Start("creating")
	}
	if c, err = container.New(s.File.Name+"-"+name, cfg); err != nil {
		return err
	}
	row.Status(verb)
	row.Info(portInfo(cfg.Ports))
	row.Status("starting")
	if _, err := runtime.Start(c, false); err != nil {
		return fmt.Errorf("service %s: %w", name, err)
	}
	if svc.Ready.Cmd == "" {
		row.Finish(progress.Done, "started")
		return nil
	}
	row.Status("waiting until ready")
	if err := s.waitReady(name, c, svc.Ready); err != nil {
		return err
	}
	row.Finish(progress.Done, "ready")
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
	board := progress.New(s.Out, progress.Compose, "pull images for "+s.File.Name)
	defer board.Stop()
	before, start, failed := cas.Counters(), time.Now(), false
	defer func() {
		if failed {
			return
		}
		st := cas.Counters().Since(before)
		summary := fmt.Sprintf("pulled %d %s · %s fetched · %s new on disk · %s", len(missing), plural(len(missing), "image", "images"),
			progress.Human(board.Fetched()), progress.Human(st.Written), progress.Seconds(time.Since(start)))
		var extra []string
		if st.ReusedBytes > 0 {
			extra = append(extra, fmt.Sprintf("   %s was already stored and reused", progress.Human(st.ReusedBytes)))
		}
		board.Done(true, summary, extra...)
	}()
	for _, name := range missing {
		row := board.Add(name, "")
		row.Info(s.File.Services[name].Image)
		row.Start("pulling")
		if _, _, _, err := registry.PullWith(s.File.Services[name].Image, progress.NestedPull(board)); err != nil {
			row.Finish(progress.Failed, "failed")
			failed = true
			board.Done(false, "could not pull "+s.File.Services[name].Image)
			return fmt.Errorf("service %s: %w", name, err)
		}
		row.Finish(progress.Done, "pulled")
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
			v := board.Add("volume", "")
			v.Info(strings.TrimPrefix(src, s.File.Name+"_"))
			v.Finish(progress.Done, "created")
		}
	}
}

func (s *Stack) waitReady(name string, c *container.Container, check project.Check) error {
	interval, timeout := check.Interval, check.Timeout
	if interval == 0 {
		interval = 250 * time.Millisecond
	}
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	startInterval := check.StartInterval
	if startInterval == 0 {
		startInterval = interval
	}
	start := time.Now()
	deadline := start.Add(check.StartPeriod + max(2*time.Minute, time.Duration(check.Retries+1)*interval))
	failures := 0
	for {
		c, err := container.Load(c.ID)
		if err != nil {
			return err
		}
		if c.State.Status != container.Running {
			return fmt.Errorf("service %s exited while waiting to be ready (see kaiten logs %s)", name, c.Name)
		}
		starting := time.Since(start) < check.StartPeriod
		code, err := runtime.Exec(c, runtime.ExecOptions{Cmd: []string{"/bin/sh", "-c", check.Cmd + " >/dev/null 2>&1"}, Timeout: timeout})
		if err == nil && code == 0 {
			return nil
		}
		if !starting {
			failures++
			if check.Retries > 0 && failures >= check.Retries {
				return fmt.Errorf("service %s is unhealthy: %s failed %d times in a row (see kaiten logs %s)", name, check.Cmd, failures, c.Name)
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("service %s was not ready after %s: %s", name, time.Since(start).Round(time.Second), check.Cmd)
		}
		if starting {
			time.Sleep(startInterval)
		} else {
			time.Sleep(interval)
		}
	}
}

func (s *Stack) Stop() {
	board := progress.New(s.Out, progress.Compose, "stop "+s.File.Name)
	start := time.Now()
	defer func() {
		board.Done(true, fmt.Sprintf("%s stopped · %s", s.File.Name, progress.Seconds(time.Since(start))))
		board.Stop()
	}()
	var wg sync.WaitGroup
	for _, c := range s.sorted() {
		row := board.Add(c.Config.Labels[labelService], "")
		row.Start("stopping")
		wg.Add(1)
		go func() {
			defer wg.Done()
			runtime.Stop(c, time.Duration(c.Config.StopTimeout)*time.Second)
			row.Finish(progress.Done, "stopped")
		}()
	}
	wg.Wait()
}

func (s *Stack) Down(volumes bool) error {
	board := progress.New(s.Out, progress.Compose, "down "+s.File.Name)
	start := time.Now()
	removed := 0
	var wg sync.WaitGroup
	errs := make(chan error, len(s.Containers()))
	for _, c := range s.sorted() {
		removed++
		row := board.Add(c.Config.Labels[labelService], "")
		row.Start("stopping")
		wg.Add(1)
		go func() {
			defer wg.Done()
			runtime.Stop(c, time.Duration(c.Config.StopTimeout)*time.Second)
			row.Status("removing")
			if err := runtime.Remove(container.Dir(c.ID)); err != nil {
				row.Finish(progress.Failed, "failed")
				errs <- err
				return
			}
			row.Finish(progress.Done, "removed")
		}()
	}
	wg.Wait()
	close(errs)
	if err := <-errs; err != nil {
		board.Done(false, "could not remove every container of "+s.File.Name)
		board.Stop()
		return err
	}
	if _, err := runtime.LoadPod(s.File.Name); err == nil {
		row := board.Add("pod", "")
		row.Info(s.File.Name)
		row.Start("removing")
		runtime.RemovePod(s.File.Name)
		row.Finish(progress.Done, "removed")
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
				row := board.Add("volume", "")
				row.Info(strings.TrimPrefix(src, s.File.Name+"_"))
				row.Start("removing")
				runtime.Remove(filepath.Dir(container.VolumeDir(src)))
				row.Finish(progress.Done, "removed")
			}
		}
	}
	board.Done(true, fmt.Sprintf("%s is down · %d containers removed · %s", s.File.Name, removed, progress.Seconds(time.Since(start))))
	board.Stop()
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

func portInfo(ports []container.Port) string {
	var out []string
	for _, p := range ports {
		host := p.HostIP
		if host == "" {
			host = "0.0.0.0"
		}
		spec := fmt.Sprintf("%s → %d", net.JoinHostPort(host, strconv.Itoa(p.HostPort)), p.ContainerPort)
		if p.Proto == "udp" {
			spec += "/udp"
		}
		out = append(out, spec)
	}
	return strings.Join(out, ", ")
}

func (s *Stack) endpoints(order []string) []string {
	width := 0
	for _, n := range order {
		width = max(width, len(n))
	}
	var out []string
	for _, n := range order {
		ports, _ := container.ParsePorts(s.File.Services[n].Ports, false, nil)
		for _, p := range ports {
			addr := fmt.Sprintf("127.0.0.1:%d", p.HostPort)
			note := "this machine only"
			if p.HostIP == "" || p.HostIP == "0.0.0.0" {
				addr = fmt.Sprintf("localhost:%d", p.HostPort)
				note = "also reachable from your network"
			} else if p.HostIP != "127.0.0.1" {
				addr, note = net.JoinHostPort(p.HostIP, strconv.Itoa(p.HostPort)), ""
			}
			line := fmt.Sprintf("   %-*s  → %s", width, n, addr)
			if note != "" {
				line += "   (" + note + ")"
			}
			out = append(out, line)
		}
	}
	return out
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
