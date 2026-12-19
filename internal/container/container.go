// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package container

import (
	"time"

	"github.com/Gthamsrim1/kaiten/internal/image"
)

type Mount struct {
	Type     string
	Source   string `json:",omitempty"`
	Target   string
	ReadOnly bool  `json:",omitempty"`
	Size     int64 `json:",omitempty"`
}

type Port struct {
	HostIP        string `json:",omitempty"`
	HostPort      int
	ContainerPort int
	Proto         string
}

type Config struct {
	Image           string
	ImageID         string
	Cmd             []string
	Env             []string
	WorkDir         string
	User            string
	Hostname        string
	Tty             bool
	Interactive     bool
	Mounts          []Mount `json:",omitempty"`
	Ports           []Port  `json:",omitempty"`
	Network         string
	Pod             string             `json:",omitempty"`
	DNS             []string           `json:",omitempty"`
	ExtraHosts      []string           `json:",omitempty"`
	ReadOnly        bool               `json:",omitempty"`
	AutoRemove      bool               `json:",omitempty"`
	StopSignal      string             `json:",omitempty"`
	StopTimeout     int                `json:",omitempty"`
	Restart         string             `json:",omitempty"`
	Memory          int64              `json:",omitempty"`
	CPUs            float64            `json:",omitempty"`
	PidsLimit       int64              `json:",omitempty"`
	Init            bool               `json:",omitempty"`
	Privileged      bool               `json:",omitempty"`
	CapAdd          []string           `json:",omitempty"`
	CapDrop         []string           `json:",omitempty"`
	Labels          map[string]string  `json:",omitempty"`
	Seccomp         string             `json:",omitempty"`
	NoNewPrivileges bool               `json:",omitempty"`
	LogMaxSize      int64              `json:",omitempty"`
	LogMaxFiles     int                `json:",omitempty"`
	Devices         []Device           `json:",omitempty"`
	Ulimits         []Ulimit           `json:",omitempty"`
	Healthcheck     *image.Healthcheck `json:",omitempty"`
	Networks        []Attachment       `json:",omitempty"`
	PidOf           string             `json:",omitempty"`
	AllowNet        []string           `json:",omitempty"`
	ShmSize         int64              `json:",omitempty"`
	GroupAdd        []string           `json:",omitempty"`
	Sysctls         map[string]string  `json:",omitempty"`
}

type Status string

const (
	Created    Status = "created"
	Running    Status = "running"
	Paused     Status = "paused"
	Exited     Status = "exited"
	Restarting Status = "restarting"
)

type State struct {
	Status     Status
	ShimPid    int       `json:",omitempty"`
	Pid        int       `json:",omitempty"`
	ExitCode   int       `json:",omitempty"`
	StartedAt  time.Time `json:",omitzero"`
	FinishedAt time.Time `json:",omitzero"`
	Error      string    `json:",omitempty"`
	Restarts   int       `json:",omitempty"`
	OOMKilled  bool      `json:",omitempty"`
	Health     *Health   `json:"-"`
}

type Container struct {
	ID      string
	Name    string
	Created time.Time
	Config  Config
	State   State `json:"-"`
}

func (c *Container) ShortID() string { return c.ID[:12] }
