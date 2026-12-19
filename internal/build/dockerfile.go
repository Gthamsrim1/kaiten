// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/platform"
	"github.com/Gthamsrim1/kaiten/internal/progress"
	"github.com/Gthamsrim1/kaiten/internal/project"
)

func (b *Builder) buildDockerfile(name string, r *project.Recipe) (*image.Image, error) {
	path := b.path(r.Dockerfile)
	row := b.board.Add("[internal] load build definition from "+filepath.Base(path), "")
	row.Start("")
	target, err := platform.Parse(b.Platform)
	if err != nil {
		row.Finish(progress.Failed, err.Error())
		return nil, err
	}
	stages, err := ParseDockerfile(path, r.Args, "@"+name+"/", target)
	if err != nil {
		row.Finish(progress.Failed, err.Error())
		return nil, err
	}
	row.Finish(progress.Done, "")
	last := stages[len(stages)-1]
	if r.Target != "" {
		last = nil
		for _, s := range stages {
			if s.Name == "@"+name+"/"+r.Target {
				last = s
			}
		}
		if last == nil {
			return nil, fmt.Errorf("target stage %q not found in %s", r.Target, filepath.Base(path))
		}
	}
	for _, s := range stages {
		if s != last {
			s.Recipe.Context = r.Context
			b.setRecipe(s.Name, s.Recipe)
		}
	}
	last.Recipe.Context, last.Recipe.Tag = r.Context, r.Tag
	b.setRecipe(name, last.Recipe)
	return b.stage(name)
}

type Stage struct {
	Name   string
	Recipe *project.Recipe
}

var argRef = regexp.MustCompile(`\$\{?([A-Za-z_][A-Za-z0-9_]*)\}?`)

func ParseDockerfile(path string, buildArgs map[string]string, prefix string, target platform.Platform) ([]*Stage, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	args := platformArgs(target)
	var stages []*Stage
	var cur *project.Recipe
	var shell []string
	names := map[string]string{}

	subst := func(s string) string {
		return argRef.ReplaceAllStringFunc(s, func(m string) string {
			k := argRef.FindStringSubmatch(m)[1]
			if v, ok := args[k]; ok {
				return v
			}
			return m
		})
	}

	for n, line := range logicalLines(string(data)) {
		instr, rest, _ := strings.Cut(line, " ")
		instr, rest = strings.ToUpper(instr), strings.TrimSpace(rest)
		if instr != "FROM" && instr != "ARG" && cur == nil {
			return nil, fmt.Errorf("%s:%d: %s before FROM", path, n+1, instr)
		}

		switch instr {
		case "ARG":
			k, v, hasDefault := strings.Cut(rest, "=")
			if bv, ok := buildArgs[k]; ok {
				v = bv
			} else if pre, ok := args[k]; ok && !hasDefault {
				v = pre
			} else if !hasDefault {
				v = os.Getenv(k)
			}
			args[k] = strings.Trim(v, `"`)
		case "FROM":
			fields, want, err := fromFlags(strings.Fields(subst(rest)))
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %w", path, n+1, err)
			}
			shell = nil
			from := fields[0]
			if key, ok := names[from]; ok {
				from = key
				for _, s := range stages {
					if s.Name == key && want == "" {
						want = s.Recipe.Platform
					}
				}
			}
			cur = &project.Recipe{From: from, Platform: want}
			key := prefix + strconv.Itoa(len(stages))
			if len(fields) == 3 && strings.EqualFold(fields[1], "AS") {
				key = prefix + fields[2]
				names[fields[2]] = key
			}
			names[strconv.Itoa(len(stages))] = key
			stages = append(stages, &Stage{Name: key, Recipe: cur})
		case "RUN":
			step, err := runStep(subst(rest))
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %w", path, n+1, err)
			}
			if jsonArray(step.Run) == nil {
				step.Shell = shell
			}
			step.Run = shellForm(step.Run)
			cur.Steps = append(cur.Steps, step)
		case "COPY", "ADD":
			spec := subst(rest)
			if words := jsonArray(spec); words != nil {
				spec = strings.Join(words, " ")
			}
			for name, key := range names {
				spec = strings.ReplaceAll(spec, "--from="+name+" ", "--from="+key+" ")
			}
			cur.Steps = append(cur.Steps, project.Step{Copy: spec, Add: instr == "ADD"})
		case "ENV":
			cur.Steps = append(cur.Steps, project.Step{Env: parseEnv(subst(rest))})
		case "WORKDIR":
			cur.Steps = append(cur.Steps, project.Step{Workdir: subst(rest)})
		case "USER":
			cur.Steps = append(cur.Steps, project.Step{User: subst(rest)})
		case "CMD":
			cur.Cmd = withShell(shell, rest)
		case "ENTRYPOINT":
			cur.Entrypoint = withShell(shell, rest)
		case "SHELL":
			if shell = jsonArray(rest); len(shell) == 0 {
				return nil, fmt.Errorf("%s:%d: SHELL needs a JSON array, e.g. [\"/bin/bash\", \"-c\"]", path, n+1)
			}
		case "VOLUME":
			vols := jsonArray(subst(rest))
			if vols == nil {
				vols = strings.Fields(subst(rest))
			}
			cur.Volumes = append(cur.Volumes, vols...)
		case "HEALTHCHECK":
			h, err := parseHealthcheck(rest)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %w", path, n+1, err)
			}
			cur.Health = h
		case "EXPOSE":
			cur.Expose = append(cur.Expose, strings.Fields(subst(rest))...)
		case "LABEL":
			if cur.Labels == nil {
				cur.Labels = map[string]string{}
			}
			for k, v := range parseEnv(rest) {
				cur.Labels[k] = v
			}
		case "STOPSIGNAL":
			cur.StopSignal = rest
		}
	}
	if len(stages) == 0 {
		return nil, fmt.Errorf("%s: no FROM instruction", path)
	}
	return stages, nil
}

func logicalLines(s string) []string {
	var out []string
	var cur strings.Builder
	for _, raw := range strings.Split(s, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "#") || (line == "" && cur.Len() == 0) {
			continue
		}
		if strings.HasSuffix(line, "\\") {
			cur.WriteString(strings.TrimSuffix(line, "\\") + " ")
			continue
		}
		cur.WriteString(line)
		if l := strings.TrimSpace(cur.String()); l != "" {
			out = append(out, l)
		}
		cur.Reset()
	}
	return out
}

func jsonArray(s string) []string {
	var words []string
	if strings.HasPrefix(s, "[") && json.Unmarshal([]byte(s), &words) == nil {
		return words
	}
	return nil
}

func runStep(rest string) (project.Step, error) {
	var step project.Step
	for strings.HasPrefix(rest, "--") {
		flag, after, _ := strings.Cut(rest, " ")
		rest = strings.TrimSpace(after)
		name, value, _ := strings.Cut(strings.TrimPrefix(flag, "--"), "=")
		if name != "mount" {
			return step, fmt.Errorf("RUN --%s is not supported", name)
		}
		m, err := runMount(value)
		if err != nil {
			return step, err
		}
		if m.Type == "cache" {
			step.Cache = append(step.Cache, m.Target)
		} else {
			step.Mounts = append(step.Mounts, m)
		}
	}
	step.Run = rest
	return step, nil
}

func shellForm(s string) string {
	if words := jsonArray(s); words != nil {
		return strings.Join(words, " ")
	}
	return s
}

func parseEnv(s string) map[string]string {
	out := map[string]string{}
	if !strings.Contains(strings.Fields(s)[0], "=") {
		k, v, _ := strings.Cut(s, " ")
		out[k] = strings.TrimSpace(v)
		return out
	}
	for _, w := range project.Split(s) {
		if k, v, ok := strings.Cut(w, "="); ok {
			out[k] = v
		}
	}
	return out
}
