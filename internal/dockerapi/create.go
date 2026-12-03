// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dockerapi

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

type portBinding struct{ HostIP, HostPort string }

type hostConfig struct {
	Binds, CapAdd, CapDrop, Dns, ExtraHosts, SecurityOpt []string
	PortBindings                                         map[string][]portBinding
	PublishAllPorts, AutoRemove, Privileged              bool
	ReadonlyRootfs                                       bool
	Init                                                 *bool
	NetworkMode                                          string
	RestartPolicy                                        struct {
		Name              string
		MaximumRetryCount int
	}
	Memory, NanoCpus, PidsLimit int64
	Tmpfs                       map[string]string
	Devices                     []struct{ PathOnHost, PathInContainer, CgroupPermissions string }
	Ulimits                     []struct {
		Name       string
		Soft, Hard int64
	}
	Mounts []struct {
		Type, Source, Target string
		ReadOnly             bool
	}
}

type createBody struct {
	Image, User, WorkingDir, Hostname, StopSignal string
	Cmd, Entrypoint, Env                          []string
	Labels                                        map[string]string
	Tty, OpenStdin                                bool
	StopTimeout                                   *int
	Healthcheck                                   *struct{ Test []string }
	HostConfig                                    hostConfig
}

type argList []string

func (a *argList) add(flag string, vals ...string) {
	for _, v := range vals {
		*a = append(*a, flag, v)
	}
}

func (a *argList) set(flag string, on bool) {
	if on {
		*a = append(*a, flag)
	}
}

func (b *createBody) args() ([]string, error) {
	if b.Image == "" {
		return nil, fmt.Errorf("no image given")
	}
	var a argList
	a.add("-e", b.Env...)
	for _, k := range sortedKeys(b.Labels) {
		a.add("-l", k+"="+b.Labels[k])
	}
	for _, kv := range [][2]string{{"-u", b.User}, {"-w", b.WorkingDir}, {"-h", b.Hostname}, {"--stop-signal", b.StopSignal}} {
		if kv[1] != "" {
			a.add(kv[0], kv[1])
		}
	}
	a.set("-t", b.Tty)
	a.set("-i", b.OpenStdin)
	if b.StopTimeout != nil {
		a.add("--stop-timeout", strconv.Itoa(*b.StopTimeout))
	}
	if hc := b.Healthcheck; hc != nil && len(hc.Test) > 0 {
		switch hc.Test[0] {
		case "NONE":
			a.set("--no-healthcheck", true)
		case "CMD-SHELL", "CMD":
			a.add("--health-cmd", strings.Join(hc.Test[1:], " "))
		}
	}
	if err := b.HostConfig.args(&a); err != nil {
		return nil, err
	}
	a.add("--pull", "never")
	cmd := b.Cmd
	if len(b.Entrypoint) > 0 {
		a.add("--entrypoint", b.Entrypoint[0])
		cmd = append(append([]string(nil), b.Entrypoint[1:]...), cmd...)
	}
	return append(append(a, b.Image), cmd...), nil
}

func (h *hostConfig) args(a *argList) error {
	a.set("-P", h.PublishAllPorts)
	a.set("--privileged", h.Privileged)
	a.set("--read-only", h.ReadonlyRootfs)
	a.set("--init", h.Init != nil && *h.Init)
	a.set("--rm", h.AutoRemove)
	a.add("-v", h.Binds...)
	a.add("--cap-add", h.CapAdd...)
	a.add("--cap-drop", h.CapDrop...)
	a.add("--dns", h.Dns...)
	a.add("--add-host", h.ExtraHosts...)
	a.add("--security-opt", h.SecurityOpt...)
	for _, port := range sortedKeys(h.PortBindings) {
		for _, pb := range h.PortBindings[port] {
			hp := pb.HostPort
			if hp == "" {
				hp, _, _ = strings.Cut(port, "/")
			}
			switch {
			case strings.Contains(pb.HostIP, ":"):
				a.add("-p", "["+pb.HostIP+"]:"+hp+":"+port)
			case pb.HostIP != "":
				a.add("-p", pb.HostIP+":"+hp+":"+port)
			default:
				a.add("-p", hp+":"+port)
			}
		}
	}
	if m := h.NetworkMode; m != "" && m != "default" && m != "bridge" {
		a.add("--network", m)
	}
	if p := h.RestartPolicy; p.Name != "" && p.Name != "no" {
		if p.Name == "on-failure" && p.MaximumRetryCount > 0 {
			p.Name += ":" + strconv.Itoa(p.MaximumRetryCount)
		}
		a.add("--restart", p.Name)
	}
	if h.Memory > 0 {
		a.add("-m", strconv.FormatInt(h.Memory, 10))
	}
	if h.NanoCpus > 0 {
		a.add("--cpus", strconv.FormatFloat(float64(h.NanoCpus)/1e9, 'f', -1, 64))
	}
	if h.PidsLimit > 0 {
		a.add("--pids-limit", strconv.FormatInt(h.PidsLimit, 10))
	}
	for _, p := range sortedKeys(h.Tmpfs) {
		a.add("--tmpfs", p)
	}
	for _, d := range h.Devices {
		a.add("--device", strings.TrimRight(d.PathOnHost+":"+d.PathInContainer+":"+d.CgroupPermissions, ":"))
	}
	for _, u := range h.Ulimits {
		a.add("--ulimit", fmt.Sprintf("%s=%d:%d", u.Name, u.Soft, u.Hard))
	}
	for _, m := range h.Mounts {
		switch m.Type {
		case "tmpfs":
			a.add("--tmpfs", m.Target)
		case "bind", "volume", "":
			spec := m.Source + ":" + m.Target
			if m.ReadOnly {
				spec += ":ro"
			}
			a.add("-v", spec)
		default:
			return fmt.Errorf("mount type %q is not supported", m.Type)
		}
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
