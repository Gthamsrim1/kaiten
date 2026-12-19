// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package compat

import (
	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/image"
)

type State struct {
	Status     string
	Running    bool
	Paused     bool
	Restarting bool
	OOMKilled  bool
	Dead       bool
	Pid        int
	ShimPid    int
	ExitCode   int
	Error      string
	StartedAt  string
	FinishedAt string
	Health     *container.Health `json:",omitempty"`
}

type PortBinding struct {
	HostIp   string
	HostPort string
}

type Mount struct {
	Type        string
	Name        string `json:",omitempty"`
	Source      string
	Destination string
	RW          bool
}

type RestartPolicy struct {
	Name              string
	MaximumRetryCount int
}

type HostConfig struct {
	Binds          []string
	NetworkMode    string
	PortBindings   map[string][]PortBinding
	RestartPolicy  RestartPolicy
	AutoRemove     bool
	CapAdd         []string
	CapDrop        []string
	Dns            []string
	ExtraHosts     []string
	Privileged     bool
	ReadonlyRootfs bool
	SecurityOpt    []string
	Tmpfs          map[string]string
	Memory         int64
	NanoCpus       int64
	PidsLimit      int64
	AllowNet       []string `json:",omitempty"`
	Init           bool
}

type Config struct {
	Hostname     string
	User         string
	Tty          bool
	OpenStdin    bool
	Env          []string
	Cmd          []string
	Image        string
	WorkingDir   string
	Labels       map[string]string
	StopSignal   string `json:",omitempty"`
	StopTimeout  int
	ExposedPorts map[string]struct{}
	Healthcheck  *image.Healthcheck `json:",omitempty"`
}

type NetworkSettings struct {
	Ports     map[string][]PortBinding
	IPAddress string
}

type ContainerJSON struct {
	Id              string
	Created         string
	Path            string
	Args            []string
	State           State
	Image           string
	Name            string
	RestartCount    int
	Driver          string
	HostConfig      HostConfig
	Mounts          []Mount
	Config          Config
	NetworkSettings NetworkSettings
}
