// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package container

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func MergeEnv(env, files, vars []string) ([]string, error) {
	for _, p := range files {
		f, err := os.Open(p)
		if err != nil {
			return nil, err
		}
		s := bufio.NewScanner(f)
		for s.Scan() {
			if line := strings.TrimSpace(s.Text()); line != "" && !strings.HasPrefix(line, "#") {
				vars = append([]string{line}, vars...)
			}
		}
		f.Close()
	}
	for _, v := range vars {
		if !strings.Contains(v, "=") {
			val, ok := os.LookupEnv(v)
			if !ok {
				continue
			}
			v += "=" + val
		}
		key, _, _ := strings.Cut(v, "=")
		env = SetEnv(env, key, v)
	}
	return env, nil
}

func SetEnv(env []string, key, kv string) []string {
	for i, e := range env {
		if strings.HasPrefix(e, key+"=") {
			env[i] = kv
			return env
		}
	}
	return append(env, kv)
}

func ParseMounts(volumes, tmpfs []string) ([]Mount, error) {
	var out []Mount
	for _, v := range volumes {
		parts := strings.Split(v, ":")
		if len(parts) < 2 || len(parts) > 3 {
			return nil, fmt.Errorf("invalid volume %q (want SRC:DST[:ro])", v)
		}
		m := Mount{Type: "volume", Source: parts[0], Target: parts[1]}
		if len(parts) == 3 {
			var err error
			if m.ReadOnly, err = mountOptions(v, parts[2]); err != nil {
				return nil, err
			}
		}
		if !IsBindSource(m.Source) {
			if err := CheckVolumeName(m.Source); err != nil {
				return nil, err
			}
		} else {
			m.Type = "bind"
			if strings.HasPrefix(m.Source, "~") {
				home, _ := os.UserHomeDir()
				m.Source = home + m.Source[1:]
			}
			abs, err := filepath.Abs(m.Source)
			if err != nil {
				return nil, err
			}
			if _, err := os.Stat(abs); err != nil {
				if err := os.MkdirAll(abs, 0o755); err != nil {
					return nil, err
				}
			}
			m.Source = abs
		}
		out = append(out, m)
	}
	for _, t := range tmpfs {
		out = append(out, Mount{Type: "tmpfs", Target: strings.SplitN(t, ":", 2)[0]})
	}
	return out, nil
}

func ParsePorts(specs []string, all bool, exposed map[string]struct{}) ([]Port, error) {
	if all {
		for p := range exposed {
			specs = append(specs, strings.Split(p, "/")[0]+":"+p)
		}
	}
	var out []Port
	for _, s := range specs {
		p := Port{Proto: "tcp"}
		if spec, proto, ok := strings.Cut(s, "/"); ok {
			s, p.Proto = spec, proto
		}
		if strings.HasPrefix(s, "[") {
			ip, rest, ok := strings.Cut(s[1:], "]:")
			if !ok || strings.Count(rest, ":") != 1 {
				return nil, fmt.Errorf("invalid port %q", s)
			}
			p.HostIP, s = ip, rest
		}
		parts := strings.Split(s, ":")
		var host, ctr string
		switch len(parts) {
		case 1:
			host, ctr = parts[0], parts[0]
		case 2:
			host, ctr = parts[0], parts[1]
		case 3:
			p.HostIP, host, ctr = parts[0], parts[1], parts[2]
		default:
			return nil, fmt.Errorf("invalid port %q", s)
		}
		var err1, err2 error
		p.HostPort, err1 = strconv.Atoi(host)
		p.ContainerPort, err2 = strconv.Atoi(ctr)
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("invalid port %q", s)
		}
		out = append(out, p)
	}
	return out, nil
}

func ParseBytes(s string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	mult := int64(1)
	switch strings.ToLower(s[len(s)-1:]) {
	case "k":
		mult = 1 << 10
	case "m":
		mult = 1 << 20
	case "g":
		mult = 1 << 30
	case "b":
	default:
		s += "b"
	}
	n, err := strconv.ParseFloat(s[:len(s)-1], 64)
	if err != nil {
		return 0, fmt.Errorf("invalid size %q", s)
	}
	return int64(n * float64(mult)), nil
}
