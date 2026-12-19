// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package stack

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"sort"

	"github.com/Gthamsrim1/kaiten/internal/build"
	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/project"
)

const (
	labelProject = "kaiten.project"
	labelService = "kaiten.service"
	labelHash    = "kaiten.config-hash"
)

type Stack struct {
	File          *project.File
	Out           io.Writer
	RemoveOrphans bool
}

func (s *Stack) Builder(noCache bool) *build.Builder {
	network := "host"
	if _, err := exec.LookPath("pasta"); err == nil {
		network = "pasta"
	}
	return &build.Builder{Dir: s.File.Dir, Recipes: s.File.Images, Tag: s.File.ImageTag,
		Network: network, Pull: "missing", NoCache: noCache, Out: s.Out}
}

func (s *Stack) lock() (func(), error) { return home.Lock("project-" + s.File.Name) }

func (s *Stack) Containers() map[string]*container.Container {
	out := map[string]*container.Container{}
	list, _ := container.List()
	for _, c := range list {
		if c.Config.Labels[labelProject] == s.File.Name {
			out[c.Config.Labels[labelService]] = c
		}
	}
	return out
}

func (s *Stack) config(name string, svc *project.Service, img *image.Image, network string) (container.Config, error) {
	if err := container.CheckRestart(svc.Restart); err != nil {
		return container.Config{}, err
	}
	ic := img.Config
	cfg := container.Config{
		Image: svc.Image, ImageID: img.ID, WorkDir: ic.WorkingDir, User: ic.User,
		Hostname: name, Network: network, Restart: svc.Restart, ReadOnly: svc.ReadOnly,
		Init: svc.Init, CPUs: svc.CPUs, StopSignal: ic.StopSignal, StopTimeout: 10,
		Labels: map[string]string{}, AllowNet: svc.AllowNet,
	}
	maps.Copy(cfg.Labels, svc.Labels)
	cfg.Labels[labelProject], cfg.Labels[labelService] = s.File.Name, name
	delete(cfg.Labels, labelHash)
	if svc.Hostname != "" {
		cfg.Hostname = svc.Hostname
	}
	switch {
	case network == "pod":
		cfg.Pod = s.File.Name
		if s.networked() {
			cfg.Network = "pasta"
		}
		if len(svc.AllowNet) > 0 {
			cfg.Network = "none"
		}
	case len(svc.AllowNet) > 0:
		return cfg, errors.New("allow_net needs pasta (apt install passt)")
	}
	entrypoint, cmd := ic.Entrypoint, ic.Cmd
	if len(svc.Entrypoint) > 0 {
		entrypoint, cmd = svc.Entrypoint, nil
	}
	if len(svc.Command) > 0 {
		cmd = svc.Command
	}
	cfg.Cmd = append(append([]string(nil), entrypoint...), cmd...)
	if svc.User != "" {
		cfg.User = svc.User
	}
	if svc.Workdir != "" {
		cfg.WorkDir = svc.Workdir
	}
	cfg.Healthcheck = ic.Healthcheck
	if r := svc.Ready; r.Cmd != "" {
		cfg.Healthcheck = &image.Healthcheck{Test: []string{"CMD-SHELL", r.Cmd}, Interval: r.Interval,
			Timeout: r.Timeout, StartPeriod: r.StartPeriod, Retries: r.Retries}
	}

	keys := make([]string, 0, len(svc.Env))
	for k := range svc.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var env []string
	for _, k := range keys {
		env = append(env, k+"="+svc.Env[k])
	}
	var files []string
	for _, f := range svc.EnvFile {
		files = append(files, s.path(f))
	}
	var err error
	if cfg.Env, err = container.MergeEnv(append([]string(nil), ic.Env...), files, env); err != nil {
		return cfg, err
	}
	if cfg.Memory, err = container.ParseBytes(svc.Memory); err != nil {
		return cfg, err
	}

	var vols []string
	for _, v := range svc.Volumes {
		vols = append(vols, s.volumeSpec(v))
	}
	if cfg.Mounts, err = container.ParseMounts(vols, svc.Tmpfs); err != nil {
		return cfg, err
	}
	for _, sec := range svc.Secrets {
		m := container.Mount{Type: "bind", Source: s.path(sec.File), Target: sec.Target, ReadOnly: true}
		if _, err := os.Stat(m.Source); err != nil {
			return cfg, fmt.Errorf("secret %s: %w", sec.Name, err)
		}
		cfg.Mounts = append(cfg.Mounts, m)
	}
	cfg.CapAdd, cfg.CapDrop, cfg.Privileged = svc.CapAdd, svc.CapDrop, svc.Privileged
	cfg.GroupAdd, cfg.Sysctls = svc.GroupAdd, svc.Sysctls
	if cfg.ShmSize, err = container.ParseBytes(svc.ShmSize); err != nil {
		return cfg, err
	}
	if err := container.CheckSysctls(cfg.Sysctls, network); err != nil {
		return cfg, err
	}
	if network == "pod" {
		if cfg.Ports, err = container.ParsePorts(svc.Ports, false, nil); err != nil {
			return cfg, err
		}
	}
	if cfg.Network == "pasta" || cfg.Network == "none" {
		if cfg.Networks, err = s.attachments(name); err != nil {
			return cfg, err
		}
		cfg.ExtraHosts = s.networkHosts(name)
	} else {
		for other := range s.File.Services {
			for _, n := range s.names(other) {
				cfg.ExtraHosts = append(cfg.ExtraHosts, n+":127.0.0.1")
			}
		}
		sort.Strings(cfg.ExtraHosts)
	}
	cfg.ExtraHosts = append(append([]string(nil), svc.ExtraHosts...), cfg.ExtraHosts...)

	data, _ := json.Marshal(cfg)
	sum := sha256.Sum256(append(data, svc.ContainerName...))
	cfg.Labels[labelHash] = hex.EncodeToString(sum[:8])
	return cfg, nil
}

func (s *Stack) names(service string) []string {
	if n := s.File.Services[service].ContainerName; n != "" && n != service {
		return []string{service, n}
	}
	return []string{service}
}

func (s *Stack) containerName(service string) string {
	if n := s.File.Services[service].ContainerName; n != "" {
		return n
	}
	return s.File.Name + "-" + service
}

func (s *Stack) wantsHostGateway() bool {
	for _, svc := range s.File.Services {
		if (container.Config{ExtraHosts: svc.ExtraHosts}).WantsHostGateway() {
			return true
		}
	}
	return false
}

func (s *Stack) ports() ([]container.Port, error) {
	var all []container.Port
	names := make([]string, 0, len(s.File.Services))
	for n := range s.File.Services {
		names = append(names, n)
	}
	sort.Strings(names)
	seen := map[string]string{}
	for _, n := range names {
		ports, err := container.ParsePorts(s.File.Services[n].Ports, false, nil)
		if err != nil {
			return nil, fmt.Errorf("service %s: %w", n, err)
		}
		for _, p := range ports {
			key := fmt.Sprintf("%d/%s", p.HostPort, p.Proto)
			if prev, dup := seen[key]; dup {
				return nil, fmt.Errorf("services %s and %s both publish %s", prev, n, key)
			}
			seen[key] = n
		}
		all = append(all, ports...)
	}
	return all, nil
}
