// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package project

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

var ComposeFiles = []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"}

func IsCompose(path string) bool {
	return strings.Contains(strings.ToLower(filepath.Base(path)), "compose")
}

var composeKeys = map[string]bool{
	"image": true, "build": true, "command": true, "entrypoint": true, "environment": true,
	"env_file": true, "ports": true, "volumes": true, "tmpfs": true, "depends_on": true,
	"healthcheck": true, "restart": true, "user": true, "working_dir": true, "mem_limit": true,
	"cpus": true, "read_only": true, "init": true, "deploy": true, "profiles": true,
	"networks": true, "container_name": true, "hostname": true, "expose": true, "labels": true,
	"stop_grace_period": true, "extra_hosts": true, "cap_add": true, "cap_drop": true,
	"privileged": true, "shm_size": true, "group_add": true, "sysctls": true, "secrets": true,
}

type composeFile struct {
	Name     string                     `yaml:"name"`
	Services map[string]*composeService `yaml:"services"`
	Secrets  map[string]composeSecret   `yaml:"secrets"`
}

type composeService struct {
	Image       string        `yaml:"image"`
	Build       *composeBuild `yaml:"build"`
	Command     Strings       `yaml:"command"`
	Entrypoint  Strings       `yaml:"entrypoint"`
	Environment kv            `yaml:"environment"`
	EnvFile     envFiles      `yaml:"env_file"`
	Ports       []yaml.Node   `yaml:"ports"`
	Volumes     []yaml.Node   `yaml:"volumes"`
	Tmpfs       Strings       `yaml:"tmpfs"`
	DependsOn   yaml.Node     `yaml:"depends_on"`
	Healthcheck *struct {
		Test          yaml.Node     `yaml:"test"`
		Disable       bool          `yaml:"disable"`
		Interval      time.Duration `yaml:"interval"`
		Timeout       time.Duration `yaml:"timeout"`
		Retries       int           `yaml:"retries"`
		StartPeriod   time.Duration `yaml:"start_period"`
		StartInterval time.Duration `yaml:"start_interval"`
	} `yaml:"healthcheck"`
	Restart    string      `yaml:"restart"`
	User       string      `yaml:"user"`
	WorkingDir string      `yaml:"working_dir"`
	MemLimit   string      `yaml:"mem_limit"`
	Cpus       string      `yaml:"cpus"`
	ReadOnly   bool        `yaml:"read_only"`
	Init       bool        `yaml:"init"`
	Profiles   []string    `yaml:"profiles"`
	Networks   Networks    `yaml:"networks"`
	ExtraHosts Hosts       `yaml:"extra_hosts"`
	CapAdd     []string    `yaml:"cap_add"`
	CapDrop    []string    `yaml:"cap_drop"`
	Privileged bool        `yaml:"privileged"`
	ShmSize    string      `yaml:"shm_size"`
	GroupAdd   []string    `yaml:"group_add"`
	Sysctls    kv          `yaml:"sysctls"`
	Secrets    []secretRef `yaml:"secrets"`
	Labels     labels      `yaml:"labels"`
	Hostname   string      `yaml:"hostname"`

	ContainerName string    `yaml:"container_name"`
	AllowNet      yaml.Node `yaml:"x-allow-net"`

	Deploy struct {
		Resources struct {
			Limits struct {
				Cpus   string `yaml:"cpus"`
				Memory string `yaml:"memory"`
			} `yaml:"limits"`
		} `yaml:"resources"`
	} `yaml:"deploy"`
}

type composeBuild struct {
	Context    string `yaml:"context"`
	Dockerfile string `yaml:"dockerfile"`
	Args       kv     `yaml:"args"`
	Target     string `yaml:"target"`
}

func (b *composeBuild) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		b.Context = n.Value
		return nil
	}
	type plain composeBuild
	return n.Decode((*plain)(b))
}

type kv map[string]string

func (m *kv) UnmarshalYAML(n *yaml.Node) error {
	*m = kv{}
	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i].Value, n.Content[i+1]
			if v.Tag == "!!null" {
				if env, ok := os.LookupEnv(k); ok {
					(*m)[k] = env
				}
				continue
			}
			(*m)[k] = v.Value
		}
	case yaml.SequenceNode:
		for _, item := range n.Content {
			k, v, ok := strings.Cut(item.Value, "=")
			if !ok {
				if env, found := os.LookupEnv(k); found {
					(*m)[k] = env
				}
				continue
			}
			(*m)[k] = v
		}
	default:
		return fmt.Errorf("line %d: want a mapping or a list of KEY=VALUE", n.Line)
	}
	return nil
}

type envFiles []string

func (e *envFiles) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*e = []string{n.Value}
		return nil
	}
	for _, item := range n.Content {
		if item.Kind == yaml.ScalarNode {
			*e = append(*e, item.Value)
			continue
		}
		var f struct {
			Path     string `yaml:"path"`
			Required *bool  `yaml:"required"`
		}
		if err := item.Decode(&f); err != nil {
			return err
		}
		*e = append(*e, f.Path)
	}
	return nil
}

func LoadCompose(path string) (*File, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dir, _ := filepath.Abs(filepath.Dir(path))
	text, err := composeInterpolate(string(raw), dotEnv(filepath.Join(dir, ".env")))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var cf composeFile
	if err := doc.Decode(&cf); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	f := &File{Name: cf.Name, Dir: dir, Images: map[string]*Recipe{}, Services: map[string]*Service{}}
	if f.Name == "" {
		f.Name = os.Getenv("COMPOSE_PROJECT_NAME")
	}
	if f.Name == "" {
		f.Name = projectSlug(dir)
	}
	if f.Warnings, err = composeIgnored(&doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, o := range []string{"compose.override.yaml", "compose.override.yml", "docker-compose.override.yaml", "docker-compose.override.yml"} {
		if _, err := os.Stat(filepath.Join(dir, o)); err == nil {
			f.Warnings = append(f.Warnings, o+" is not merged; pass the settings you need in "+filepath.Base(path))
		}
	}

	active := strings.Split(os.Getenv("COMPOSE_PROFILES"), ",")
	ready := map[string]bool{}
	for name, cs := range cf.Services {
		if len(cs.Profiles) > 0 && !slices.ContainsFunc(cs.Profiles, func(p string) bool { return slices.Contains(active, p) }) {
			continue
		}
		svc, err := convertService(f, name, cs, ready)
		if err != nil {
			return nil, fmt.Errorf("%s: service %s: %w", path, name, err)
		}
		if svc.Secrets, err = f.secrets(name, cs.Secrets, cf.Secrets); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		f.Services[name] = svc
	}
	for name, svc := range f.Services {
		var after []string
		for _, dep := range svc.After {
			if f.Services[dep] != nil {
				after = append(after, dep)
			} else if cf.Services[dep] == nil {
				return nil, fmt.Errorf("%s: service %s: depends_on: unknown service %q", path, name, dep)
			}
		}
		svc.After = after
	}
	for name := range ready {
		svc, cs := f.Services[name], cf.Services[name]
		if svc == nil {
			continue
		}
		if cs.Healthcheck == nil || cs.Healthcheck.Disable {
			f.Warnings = append(f.Warnings, "service "+name+": depends_on condition service_healthy needs a healthcheck; not waiting for it")
			continue
		}
		h := cs.Healthcheck
		cmd, err := healthTest(&h.Test)
		if err != nil {
			return nil, fmt.Errorf("%s: service %s: healthcheck: %w", path, name, err)
		}
		if cmd != "" {
			svc.Ready = Check{Cmd: cmd, Interval: h.Interval, Timeout: h.Timeout, Retries: h.Retries,
				StartPeriod: h.StartPeriod, StartInterval: h.StartInterval}
		}
		if cmd == "" {
			f.Warnings = append(f.Warnings, "service "+name+": depends_on condition service_healthy needs a healthcheck; not waiting for it")
		}
	}
	sort.Strings(f.Warnings)
	return f, f.validate()
}

func convertService(f *File, name string, cs *composeService, ready map[string]bool) (*Service, error) {
	svc := &Service{
		Image: cs.Image, Command: cs.Command, Entrypoint: cs.Entrypoint, Env: cs.Environment,
		EnvFile: Strings(cs.EnvFile), Tmpfs: cs.Tmpfs, User: cs.User, Workdir: cs.WorkingDir,
		ReadOnly: cs.ReadOnly, Init: cs.Init, Memory: cs.MemLimit, Networks: cs.Networks,
		ExtraHosts: cs.ExtraHosts, CapAdd: cs.CapAdd, CapDrop: cs.CapDrop, Privileged: cs.Privileged,
		ShmSize: cs.ShmSize, GroupAdd: cs.GroupAdd, Sysctls: cs.Sysctls, Labels: cs.Labels,
		Hostname: cs.Hostname, ContainerName: cs.ContainerName, AllowNetNode: cs.AllowNet,
	}
	switch cs.Restart {
	case "", "no":
	default:
		svc.Restart = cs.Restart
	}
	if l := cs.Deploy.Resources.Limits; l.Memory != "" {
		svc.Memory = l.Memory
	}
	cpus := cs.Cpus
	if l := cs.Deploy.Resources.Limits; l.Cpus != "" {
		cpus = l.Cpus
	}
	if cpus != "" {
		v, err := strconv.ParseFloat(cpus, 64)
		if err != nil {
			return nil, fmt.Errorf("cpus: %q is not a number", cpus)
		}
		svc.CPUs = v
	}

	if b := cs.Build; b != nil {
		ctx := b.Context
		if ctx == "" {
			ctx = "."
		}
		df := b.Dockerfile
		if df == "" {
			df = "Dockerfile"
		}
		if !filepath.IsAbs(df) {
			df = filepath.Join(ctx, df)
		}
		f.Images[name] = &Recipe{Dockerfile: df, Context: ctx, Target: b.Target, Args: b.Args, Tag: cs.Image}
		svc.Image = name
	} else if svc.Image == "" {
		return nil, fmt.Errorf("image or build is required")
	}

	for i := range cs.Ports {
		p, err := composePort(&cs.Ports[i])
		if err != nil {
			return nil, err
		}
		svc.Ports = append(svc.Ports, p)
	}
	for i := range cs.Volumes {
		v, tmpfs, err := composeVolume(name, &cs.Volumes[i])
		if err != nil {
			return nil, err
		}
		if tmpfs {
			svc.Tmpfs = append(svc.Tmpfs, v)
		} else {
			svc.Volumes = append(svc.Volumes, v)
		}
	}

	switch cs.DependsOn.Kind {
	case 0:
	case yaml.SequenceNode:
		for _, d := range cs.DependsOn.Content {
			svc.After = append(svc.After, d.Value)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(cs.DependsOn.Content); i += 2 {
			dep := cs.DependsOn.Content[i].Value
			var opts struct {
				Condition string `yaml:"condition"`
			}
			if err := cs.DependsOn.Content[i+1].Decode(&opts); err != nil {
				return nil, err
			}
			svc.After = append(svc.After, dep)
			switch opts.Condition {
			case "service_healthy":
				ready[dep] = true
			case "service_completed_successfully":
				f.Warnings = append(f.Warnings, "service "+name+": depends_on condition service_completed_successfully is treated as service_started")
			}
		}
	default:
		return nil, fmt.Errorf("depends_on: want a list or a mapping")
	}
	sort.Strings(svc.After)
	return svc, nil
}

func composePort(n *yaml.Node) (string, error) {
	if n.Kind == yaml.ScalarNode {
		return n.Value, nil
	}
	var p struct {
		Target    string `yaml:"target"`
		Published string `yaml:"published"`
		HostIP    string `yaml:"host_ip"`
		Protocol  string `yaml:"protocol"`
	}
	if err := n.Decode(&p); err != nil {
		return "", err
	}
	if p.Target == "" {
		return "", fmt.Errorf("ports: line %d: target is required", n.Line)
	}
	s := p.Target
	if p.Published != "" {
		s = p.Published + ":" + s
		if strings.Contains(p.HostIP, ":") {
			s = "[" + p.HostIP + "]:" + s
		} else if p.HostIP != "" {
			s = p.HostIP + ":" + s
		}
	}
	if p.Protocol != "" {
		s += "/" + p.Protocol
	}
	return s, nil
}

func composeVolume(service string, n *yaml.Node) (string, bool, error) {
	var typ, src, dst string
	var ro bool
	if n.Kind == yaml.ScalarNode {
		parts := strings.Split(n.Value, ":")
		if len(parts) == 1 {
			dst = parts[0]
		} else {
			src, dst = parts[0], parts[1]
			ro = len(parts) == 3 && slices.Contains(strings.Split(parts[2], ","), "ro")
		}
	} else {
		var v struct {
			Type     string `yaml:"type"`
			Source   string `yaml:"source"`
			Target   string `yaml:"target"`
			ReadOnly bool   `yaml:"read_only"`
		}
		if err := n.Decode(&v); err != nil {
			return "", false, err
		}
		typ, src, dst, ro = v.Type, v.Source, v.Target, v.ReadOnly
	}
	if dst == "" {
		return "", false, fmt.Errorf("volumes: line %d: target is required", n.Line)
	}
	if typ == "tmpfs" {
		return dst, true, nil
	}
	if src == "" {
		src = service + sanitize(strings.ReplaceAll(dst, "/", "-"))
	}
	if ro {
		return src + ":" + dst + ":ro", false, nil
	}
	return src + ":" + dst, false, nil
}

func healthTest(n *yaml.Node) (string, error) {
	if n.Kind == yaml.ScalarNode {
		return n.Value, nil
	}
	var test []string
	if err := n.Decode(&test); err != nil || len(test) == 0 {
		return "", fmt.Errorf("test: want a string or a list")
	}
	switch test[0] {
	case "NONE":
		return "", nil
	case "CMD-SHELL":
		return strings.Join(test[1:], " "), nil
	case "CMD":
		quoted := make([]string, len(test)-1)
		for i, a := range test[1:] {
			quoted[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
		return strings.Join(quoted, " "), nil
	}
	return "", fmt.Errorf("test: %q is not supported", test[0])
}

func composeIgnored(doc *yaml.Node) ([]string, error) {
	var out []string
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, nil
	}
	top := doc.Content[0]
	for i := 0; i+1 < len(top.Content); i += 2 {
		key, val := top.Content[i].Value, top.Content[i+1]
		switch {
		case key == "name" || key == "version" || key == "networks" || key == "secrets" || strings.HasPrefix(key, "x-"):
		case key == "volumes":
			for j := 0; j+1 < len(val.Content); j += 2 {
				if len(val.Content[j+1].Content) > 0 {
					out = append(out, "volume "+val.Content[j].Value+": options are ignored")
				}
			}
		case key == "services":
			for j := 0; j+1 < len(val.Content); j += 2 {
				name, svc := val.Content[j].Value, val.Content[j+1]
				if err := checkAllowNetKey(name, svc); err != nil {
					return nil, err
				}
				for k := 0; k+1 < len(svc.Content); k += 2 {
					sk := svc.Content[k].Value
					if !composeKeys[sk] && !strings.HasPrefix(sk, "x-") {
						out = append(out, "service "+name+": "+sk+" is not supported and is ignored")
					}
				}
			}
		default:
			out = append(out, key+" is not supported and is ignored")
		}
	}
	return out, nil
}

var composeVar = regexp.MustCompile(`\$(\$|\{[^}]*\}|[A-Za-z_][A-Za-z0-9_]*)`)

func composeInterpolate(s string, vars map[string]string) (string, error) {
	var err error
	out := composeVar.ReplaceAllStringFunc(s, func(m string) string {
		body := m[1:]
		if body == "$" {
			return "$"
		}
		if !strings.HasPrefix(body, "{") {
			v, _ := lookupVar(body, vars)
			return v
		}
		body = body[1 : len(body)-1]
		i := strings.IndexAny(body, ":-?")
		if i < 0 {
			v, _ := lookupVar(body, vars)
			return v
		}
		name, op := body[:i], body[i:]
		v, set := lookupVar(name, vars)
		empty := !set || (strings.HasPrefix(op, ":") && v == "")
		op = strings.TrimPrefix(op, ":")
		switch {
		case strings.HasPrefix(op, "-"):
			if empty {
				return op[1:]
			}
		case strings.HasPrefix(op, "+"):
			if empty {
				return ""
			}
			return op[1:]
		case strings.HasPrefix(op, "?"):
			if empty && err == nil {
				err = fmt.Errorf("variable %s is required: %s", name, op[1:])
			}
		}
		return v
	})
	return out, err
}

func lookupVar(name string, vars map[string]string) (string, bool) {
	if v, ok := os.LookupEnv(name); ok {
		return v, true
	}
	v, ok := vars[name]
	return v, ok
}
