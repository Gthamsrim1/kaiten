// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package container

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/seccomp"
)

func (c *Config) ApplySecurityOpt(opts []string) error {
	for _, o := range opts {
		key, val, _ := strings.Cut(strings.Replace(o, ":", "=", 1), "=")
		switch key {
		case "seccomp":
			if val == "unconfined" {
				c.Seccomp = val
				continue
			}
			data, err := os.ReadFile(val)
			if err != nil {
				return fmt.Errorf("seccomp profile: %w", err)
			}
			p, err := seccomp.Parse(data)
			if err == nil {
				_, err = p.Compile(nil)
			}
			if err != nil && err != seccomp.ErrUnsupported {
				return fmt.Errorf("%s: %w", val, err)
			}
			c.Seccomp = string(data)
		case "no-new-privileges":
			if val != "" && val != "true" && val != "false" {
				return fmt.Errorf("invalid --security-opt %q", o)
			}
			c.NoNewPrivileges = val != "false"
		default:
			return fmt.Errorf("--security-opt %q is not supported (seccomp=, no-new-privileges)", o)
		}
	}
	return nil
}

func (c *Config) ApplyLogOpt(opts []string) error {
	for _, o := range opts {
		for _, kv := range strings.Split(o, ",") {
			key, val, _ := strings.Cut(kv, "=")
			var err error
			switch key {
			case "max-size":
				if c.LogMaxSize, err = ParseBytes(val); err == nil && c.LogMaxSize <= 0 {
					err = fmt.Errorf("must be positive")
				}
			case "max-file":
				if c.LogMaxFiles, err = strconv.Atoi(val); err == nil && c.LogMaxFiles < 1 {
					err = fmt.Errorf("must be at least 1")
				}
			default:
				err = fmt.Errorf("not supported (max-size, max-file)")
			}
			if err != nil {
				return fmt.Errorf("--log-opt %s: %w", kv, err)
			}
		}
	}
	return nil
}
