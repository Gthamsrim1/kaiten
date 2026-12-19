// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package image

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Config struct {
	User         string              `json:",omitempty"`
	ExposedPorts map[string]struct{} `json:",omitempty"`
	Env          []string            `json:",omitempty"`
	Entrypoint   []string            `json:",omitempty"`
	Cmd          []string            `json:",omitempty"`
	Volumes      map[string]struct{} `json:",omitempty"`
	WorkingDir   string              `json:",omitempty"`
	Labels       map[string]string   `json:",omitempty"`
	StopSignal   string              `json:",omitempty"`
	Healthcheck  *Healthcheck        `json:",omitempty"`
}

type Healthcheck struct {
	Test        []string      `json:",omitempty"`
	Interval    time.Duration `json:",omitempty"`
	Timeout     time.Duration `json:",omitempty"`
	StartPeriod time.Duration `json:",omitempty"`
	Retries     int           `json:",omitempty"`
}

type Image struct {
	ID           string
	Created      time.Time
	Architecture string
	OS           string
	Config       Config
	Layers       []string
	Size         int64
	RepoDigests  []string  `json:",omitempty"`
	Intermediate bool      `json:",omitempty"`
	Author       string    `json:",omitempty"`
	Comment      string    `json:",omitempty"`
	History      []History `json:",omitempty"`
}

func ShortID(id string) string {
	id = strings.TrimPrefix(id, "sha256:")
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

func hexOf(digest string) string {
	return filepath.Base(strings.TrimPrefix(digest, "sha256:"))
}

var digestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func CheckDigest(digest string) error {
	if !digestPattern.MatchString(digest) {
		return fmt.Errorf("invalid digest %q", digest)
	}
	return nil
}
