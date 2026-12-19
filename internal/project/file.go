// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package project

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"gopkg.in/yaml.v3"
)

type File struct {
	Name     string              `yaml:"name"`
	Images   map[string]*Recipe  `yaml:"images"`
	Services map[string]*Service `yaml:"services"`
	Dir      string              `yaml:"-"`
	Warnings []string            `yaml:"-"`
}

type Recipe struct {
	From       string             `yaml:"from"`
	Dockerfile string             `yaml:"dockerfile"`
	Context    string             `yaml:"context"`
	Target     string             `yaml:"target"`
	Tag        string             `yaml:"tag"`
	Args       map[string]string  `yaml:"args"`
	Env        map[string]string  `yaml:"env"`
	Workdir    string             `yaml:"workdir"`
	User       string             `yaml:"user"`
	Steps      []Step             `yaml:"steps"`
	Cmd        Strings            `yaml:"cmd"`
	Entrypoint Strings            `yaml:"entrypoint"`
	Expose     []string           `yaml:"expose"`
	Labels     map[string]string  `yaml:"labels"`
	StopSignal string             `yaml:"stop_signal"`
	Volumes    []string           `yaml:"volumes"`
	Health     *image.Healthcheck `yaml:"-"`
	Platform   string             `yaml:"-"`
}

type Step struct {
	Run     string            `yaml:"run"`
	Cache   Strings           `yaml:"cache"`
	Copy    string            `yaml:"copy"`
	Env     map[string]string `yaml:"env"`
	Workdir string            `yaml:"workdir"`
	User    string            `yaml:"user"`
	Shell   Strings           `yaml:"shell"`
	Mounts  []RunMount        `yaml:"-"`
	Add     bool              `yaml:"-"`
}

type RunMount struct {
	Type     string
	ID       string
	Source   string
	Target   string
	Required bool
	Writable bool
}

type Service struct {
	Image      string            `yaml:"image"`
	Command    Strings           `yaml:"command"`
	Entrypoint Strings           `yaml:"entrypoint"`
	Env        map[string]string `yaml:"env"`
	EnvFile    Strings           `yaml:"env_file"`
	Ports      []string          `yaml:"ports"`
	Volumes    []string          `yaml:"volumes"`
	Tmpfs      []string          `yaml:"tmpfs"`
	After      []string          `yaml:"after"`
	Ready      Check             `yaml:"ready"`
	Restart    string            `yaml:"restart"`
	User       string            `yaml:"user"`
	Workdir    string            `yaml:"workdir"`
	Memory     string            `yaml:"memory"`
	CPUs       float64           `yaml:"cpus"`
	ReadOnly   bool              `yaml:"read_only"`
	Init       bool              `yaml:"init"`
	Networks   Networks          `yaml:"networks"`
	ExtraHosts Hosts             `yaml:"extra_hosts"`
	CapAdd     []string          `yaml:"cap_add"`
	CapDrop    []string          `yaml:"cap_drop"`
	Privileged bool              `yaml:"privileged"`
	ShmSize    string            `yaml:"shm_size"`
	GroupAdd   []string          `yaml:"group_add"`
	Sysctls    map[string]string `yaml:"sysctls"`
	Secrets    []Secret          `yaml:"-"`
	Labels     map[string]string `yaml:"labels"`
	Hostname   string            `yaml:"hostname"`

	ContainerName string    `yaml:"container_name"`
	AllowNetNode  yaml.Node `yaml:"allow_net"`
	AllowNet      []string  `yaml:"-"`
}

type Check struct {
	Cmd           string        `yaml:"cmd"`
	Interval      time.Duration `yaml:"interval"`
	Timeout       time.Duration `yaml:"timeout"`
	Retries       int           `yaml:"retries"`
	StartPeriod   time.Duration `yaml:"start_period"`
	StartInterval time.Duration `yaml:"start_interval"`
}

func (c *Check) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		c.Cmd = n.Value
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		switch k := n.Content[i].Value; k {
		case "cmd", "interval", "timeout", "retries", "start_period", "start_interval":
		default:
			return fmt.Errorf("line %d: ready: unknown field %q", n.Content[i].Line, k)
		}
	}
	type plain Check
	return n.Decode((*plain)(c))
}

type Strings []string

func (s *Strings) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*s = Split(n.Value)
		return nil
	}
	var list []string
	err := n.Decode(&list)
	*s = list
	return err
}

func Load(path string) (*File, error) {
	if IsCompose(path) {
		return LoadCompose(path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dir, _ := filepath.Abs(filepath.Dir(path))
	vars := dotEnv(filepath.Join(dir, ".env"))

	var f File
	dec := yaml.NewDecoder(strings.NewReader(interpolate(string(raw), vars)))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("%s: %w (a Compose file needs \"compose\" in its name)", path, err)
	}
	f.Dir = dir
	if f.Name == "" {
		f.Name = projectSlug(dir)
	}
	return &f, f.validate()
}

var projectName = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]*$`)

func (f *File) validate() error {
	if !projectName.MatchString(f.Name) {
		return fmt.Errorf("invalid project name %q: use lowercase letters, digits, '_', '.' and '-', starting with a letter or digit", f.Name)
	}
	for name, s := range f.Services {
		if s.Image == "" {
			return fmt.Errorf("service %s: image is required", name)
		}
		if s.ContainerName != "" && !networkName.MatchString(s.ContainerName) {
			return fmt.Errorf("service %s: invalid container_name %q", name, s.ContainerName)
		}
		if err := s.parseAllowNet(); err != nil {
			return fmt.Errorf("service %s: %w", name, err)
		}
		if s.Ready.Cmd == "" && s.Ready != (Check{}) {
			return fmt.Errorf("service %s: ready: cmd is required", name)
		}
		if s.Ready.Interval < 0 || s.Ready.Timeout < 0 || s.Ready.Retries < 0 || s.Ready.StartPeriod < 0 || s.Ready.StartInterval < 0 {
			return fmt.Errorf("service %s: ready: timings and retries cannot be negative", name)
		}
		for _, v := range s.Volumes {
			src, _, _ := strings.Cut(v, ":")
			if !container.IsBindSource(src) {
				if err := container.CheckVolumeName(src); err != nil {
					return fmt.Errorf("service %s: %w", name, err)
				}
			}
		}
		for _, dep := range s.After {
			if f.Services[dep] == nil {
				return fmt.Errorf("service %s: after: unknown service %q", name, dep)
			}
		}
	}
	for name, r := range f.Images {
		if (r.From == "") == (r.Dockerfile == "") {
			return fmt.Errorf("image %s: set exactly one of from or dockerfile", name)
		}
		if r.Target != "" && r.Dockerfile == "" {
			return fmt.Errorf("image %s: target needs dockerfile", name)
		}
	}
	_, err := f.Order()
	return err
}

func (f *File) Order() ([]string, error) {
	names := make([]string, 0, len(f.Services))
	for n := range f.Services {
		names = append(names, n)
	}
	sort.Strings(names)

	var out []string
	state := map[string]int{}
	var visit func(n string) error
	visit = func(n string) error {
		switch state[n] {
		case 1:
			return fmt.Errorf("service %s: dependency cycle", n)
		case 2:
			return nil
		}
		state[n] = 1
		for _, d := range f.Services[n].After {
			if err := visit(d); err != nil {
				return err
			}
		}
		state[n] = 2
		out = append(out, n)
		return nil
	}
	for _, n := range names {
		if err := visit(n); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (f *File) ImageTag(name string) string {
	if r := f.Images[name]; r != nil && r.Tag != "" {
		return r.Tag
	}
	return f.Name + "-" + name + ":latest"
}

var varRef = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(:-([^}]*))?\}`)

func interpolate(s string, vars map[string]string) string {
	return varRef.ReplaceAllStringFunc(s, func(m string) string {
		g := varRef.FindStringSubmatch(m)
		if v, ok := os.LookupEnv(g[1]); ok && v != "" {
			return v
		}
		if v, ok := vars[g[1]]; ok && v != "" {
			return v
		}
		return g[3]
	})
}

func dotEnv(path string) map[string]string {
	vars := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return vars
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if k, v, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, "#") {
			vars[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return vars
}

func sanitize(s string) string {
	s = strings.ToLower(s)
	return regexp.MustCompile(`[^a-z0-9_.-]+`).ReplaceAllString(s, "-")
}

func projectSlug(dir string) string {
	if s := strings.TrimLeft(sanitize(filepath.Base(dir)), "-_."); s != "" {
		return s
	}
	return "project"
}

func Split(line string) []string {
	var (
		words []string
		cur   strings.Builder
		quote rune
		in    bool
	)
	for i := 0; i < len(line); i++ {
		r := rune(line[i])
		switch {
		case r == '\\' && quote != '\'' && i+1 < len(line):
			i++
			cur.WriteByte(line[i])
			in = true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote, in = r, true
		case r == ' ' || r == '\t' || r == '\n':
			if in {
				words = append(words, cur.String())
				cur.Reset()
				in = false
			}
		default:
			cur.WriteRune(r)
			in = true
		}
	}
	if in {
		words = append(words, cur.String())
	}
	return words
}
