// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"fmt"
	goruntime "runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/project"
)

var nativePlatform = "linux/" + goruntime.GOARCH

func platformArgs() map[string]string {
	return map[string]string{
		"BUILDPLATFORM": nativePlatform, "TARGETPLATFORM": nativePlatform, "BUILDOS": "linux", "TARGETOS": "linux",
		"BUILDARCH": goruntime.GOARCH, "TARGETARCH": goruntime.GOARCH,
	}
}

func CheckPlatform(p string) error {
	if p == "" || p == nativePlatform || p == "linux" {
		return nil
	}
	return fmt.Errorf("platform %s is not supported: kaiten builds only for this machine (%s)", p, nativePlatform)
}

func fromFlags(fields []string) ([]string, error) {
	for len(fields) > 0 && strings.HasPrefix(fields[0], "--") {
		name, value, _ := strings.Cut(strings.TrimPrefix(fields[0], "--"), "=")
		if name != "platform" {
			return nil, fmt.Errorf("FROM --%s is not supported", name)
		}
		if err := CheckPlatform(value); err != nil {
			return nil, err
		}
		fields = fields[1:]
	}
	if len(fields) == 0 {
		return nil, fmt.Errorf("FROM needs an image")
	}
	return fields, nil
}

func withShell(shell []string, s string) []string {
	if words := jsonArray(s); words != nil {
		return words
	}
	if len(shell) > 0 {
		return append(append([]string(nil), shell...), s)
	}
	return []string{"/bin/sh", "-c", s}
}

func parseHealthcheck(rest string) (*image.Healthcheck, error) {
	if strings.EqualFold(strings.TrimSpace(rest), "NONE") {
		return &image.Healthcheck{Test: []string{"NONE"}}, nil
	}
	h := &image.Healthcheck{}
	for strings.HasPrefix(rest, "--") {
		flag, after, _ := strings.Cut(rest, " ")
		rest = strings.TrimSpace(after)
		name, value, _ := strings.Cut(strings.TrimPrefix(flag, "--"), "=")
		var err error
		switch name {
		case "interval":
			h.Interval, err = time.ParseDuration(value)
		case "timeout":
			h.Timeout, err = time.ParseDuration(value)
		case "start-period":
			h.StartPeriod, err = time.ParseDuration(value)
		case "retries":
			h.Retries, err = strconv.Atoi(value)
		default:
			err = fmt.Errorf("unknown option")
		}
		if err != nil {
			return nil, fmt.Errorf("HEALTHCHECK --%s: %v", name, err)
		}
	}
	cmd, ok := strings.CutPrefix(rest, "CMD ")
	if !ok {
		return nil, fmt.Errorf("HEALTHCHECK needs CMD or NONE")
	}
	if words := jsonArray(strings.TrimSpace(cmd)); words != nil {
		h.Test = append([]string{"CMD"}, words...)
	} else {
		h.Test = []string{"CMD-SHELL", strings.TrimSpace(cmd)}
	}
	return h, nil
}

func runMount(value string) (project.RunMount, error) {
	opts := map[string]string{"type": "bind"}
	for _, kv := range strings.Split(value, ",") {
		k, v, hasValue := strings.Cut(kv, "=")
		if !hasValue {
			v = "true"
		}
		opts[k] = v
	}
	m := project.RunMount{Type: opts["type"], ID: opts["id"], Target: opts["target"] + opts["dst"] + opts["destination"],
		Source: opts["source"] + opts["src"], Required: opts["required"] == "true", Writable: opts["rw"] == "true" || opts["readwrite"] == "true"}
	switch m.Type {
	case "secret":
		if m.ID == "" {
			m.ID = strings.TrimPrefix(m.Target, "/run/secrets/")
		}
		if m.ID == "" {
			return m, fmt.Errorf("RUN --mount=type=secret needs an id")
		}
		if m.Target == "" {
			m.Target = "/run/secrets/" + m.ID
		}
	case "ssh":
		if m.ID == "" {
			m.ID = "default"
		}
		if m.Target == "" {
			m.Target = "/run/buildkit/ssh_agent.0"
		}
	case "bind":
		if opts["from"] != "" {
			return m, fmt.Errorf("RUN --mount=type=bind,from= is not supported; COPY --from the files instead")
		}
		if m.Target == "" {
			return m, fmt.Errorf("RUN --mount=type=bind needs a target")
		}
		if m.Source == "" {
			m.Source = "."
		}
	case "cache", "tmpfs":
		if m.Target == "" {
			return m, fmt.Errorf("RUN --mount=type=%s needs a target", m.Type)
		}
	default:
		return m, fmt.Errorf("RUN --mount=type=%s is not supported", m.Type)
	}
	return m, nil
}
