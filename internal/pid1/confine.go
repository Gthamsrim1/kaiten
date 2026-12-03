// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pid1

import (
	"errors"
	"fmt"
	"math"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/seccomp"
	"golang.org/x/sys/unix"
)

func confine(cfg container.Config) error {
	unix.Prctl(unix.PR_SET_THP_DISABLE, 0, 0, 0, 0)
	if err := unix.CloseRange(3, math.MaxUint32, unix.CLOSE_RANGE_CLOEXEC); err != nil {
		return fmt.Errorf("close_range: %w", err)
	}
	for _, u := range cfg.Ulimits {
		res, _ := container.RlimitResource(u.Name)
		lim := unix.Rlimit{Cur: uint64(u.Soft), Max: uint64(u.Hard)}
		if err := unix.Setrlimit(res, &lim); err != nil {
			return fmt.Errorf("ulimit %s=%d:%d: %w (a rootless container cannot raise a limit above the host's hard limit)", u.Name, u.Soft, u.Hard, err)
		}
	}
	if cfg.NoNewPrivileges {
		if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
			return err
		}
	}
	if cfg.Privileged {
		return nil
	}
	kept, err := dropCaps(cfg.CapAdd, cfg.CapDrop)
	if err != nil || cfg.Seccomp == "unconfined" {
		return err
	}
	p, err := seccomp.Parse([]byte(cfg.Seccomp))
	if err != nil {
		return err
	}
	prog, err := p.Compile(kept)
	if errors.Is(err, seccomp.ErrUnsupported) {
		return nil
	}
	if err != nil {
		return err
	}
	return seccomp.Install(prog)
}

func hideExe() { unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0) }
