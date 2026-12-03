// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package compat

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
)

func stamp(t time.Time) string {
	if t.IsZero() {
		return "0001-01-01T00:00:00Z"
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func Container(c *container.Container) ContainerJSON {
	cfg, st := c.Config, c.State
	j := ContainerJSON{Id: c.ID, Created: stamp(c.Created), Image: cfg.ImageID, Name: "/" + c.Name,
		RestartCount: st.Restarts, Driver: "kaiten",
		State: State{Status: string(st.Status), Running: st.Status == container.Running || st.Status == container.Paused,
			Paused: st.Status == container.Paused, Restarting: st.Status == container.Restarting,
			OOMKilled: st.ExitCode == 137 && st.Status == container.Exited, Pid: st.Pid, ShimPid: st.ShimPid,
			ExitCode: st.ExitCode, Error: st.Error, StartedAt: stamp(st.StartedAt), FinishedAt: stamp(st.FinishedAt), Health: st.Health},
		Config: Config{Hostname: cfg.Hostname, User: cfg.User, Tty: cfg.Tty, OpenStdin: cfg.Interactive,
			Env: cfg.Env, Cmd: cfg.Cmd, Image: cfg.Image, WorkingDir: cfg.WorkDir, Labels: cfg.Labels,
			StopSignal: cfg.StopSignal, StopTimeout: cfg.StopTimeout, ExposedPorts: map[string]struct{}{}, Healthcheck: cfg.Healthcheck},
		HostConfig: HostConfig{NetworkMode: network(cfg), AutoRemove: cfg.AutoRemove, CapAdd: cfg.CapAdd,
			CapDrop: cfg.CapDrop, Dns: cfg.DNS, ExtraHosts: cfg.ExtraHosts, Privileged: cfg.Privileged,
			ReadonlyRootfs: cfg.ReadOnly, Memory: cfg.Memory, NanoCpus: int64(cfg.CPUs * 1e9),
			PidsLimit: cfg.PidsLimit, Init: cfg.Init, Tmpfs: map[string]string{}},
		NetworkSettings: NetworkSettings{Ports: map[string][]PortBinding{}},
	}
	if len(cfg.Cmd) > 0 {
		j.Path, j.Args = cfg.Cmd[0], cfg.Cmd[1:]
	}
	if j.Config.Labels == nil {
		j.Config.Labels = map[string]string{}
	}
	name, n, _ := strings.Cut(cfg.Restart, ":")
	if name == "" {
		name = "no"
	}
	j.HostConfig.RestartPolicy.Name = name
	j.HostConfig.RestartPolicy.MaximumRetryCount, _ = strconv.Atoi(n)
	if cfg.NoNewPrivileges {
		j.HostConfig.SecurityOpt = append(j.HostConfig.SecurityOpt, "no-new-privileges")
	}
	if cfg.Seccomp == "unconfined" {
		j.HostConfig.SecurityOpt = append(j.HostConfig.SecurityOpt, "seccomp=unconfined")
	}
	j.HostConfig.PortBindings = ports(cfg.Ports)
	if j.State.Running {
		j.NetworkSettings.Ports = ports(cfg.Ports)
	}
	for _, p := range cfg.Ports {
		j.Config.ExposedPorts[portKey(p)] = struct{}{}
	}
	for _, m := range cfg.Mounts {
		switch m.Type {
		case "tmpfs":
			j.HostConfig.Tmpfs[m.Target] = ""
		case "volume":
			j.Mounts = append(j.Mounts, Mount{Type: "volume", Name: m.Source, Source: container.VolumeDir(m.Source), Destination: m.Target, RW: !m.ReadOnly})
		default:
			j.Mounts = append(j.Mounts, Mount{Type: "bind", Source: m.Source, Destination: m.Target, RW: !m.ReadOnly})
			j.HostConfig.Binds = append(j.HostConfig.Binds, m.Source+":"+m.Target+map[bool]string{true: ":ro"}[m.ReadOnly])
		}
	}
	return j
}

func network(cfg container.Config) string {
	switch {
	case cfg.Pod != "":
		return "pod:" + cfg.Pod
	case cfg.Network == "pasta", cfg.Network == "":
		return "default"
	}
	return cfg.Network
}

func portKey(p container.Port) string {
	proto := p.Proto
	if proto == "" {
		proto = "tcp"
	}
	return fmt.Sprintf("%d/%s", p.ContainerPort, proto)
}

func ports(list []container.Port) map[string][]PortBinding {
	out := map[string][]PortBinding{}
	for _, p := range list {
		host := p.HostIP
		if host == "" {
			host = "0.0.0.0"
		}
		out[portKey(p)] = append(out[portKey(p)], PortBinding{HostIp: host, HostPort: strconv.Itoa(p.HostPort)})
	}
	return out
}
