// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cas

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

func (s *Store) usageBase() string { return filepath.Clean(s.dir) + ".usage" }
func (s *Store) usageLog() string  { return filepath.Clean(s.dir) + ".usage.log" }

func (s *Store) addUsage(n int64) {
	f, err := os.OpenFile(s.usageLog(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	f.Write([]byte(strconv.FormatInt(n, 10) + "\n"))
	f.Close()
}

func (s *Store) Usage() (int64, error) {
	base, err := os.ReadFile(s.usageBase())
	if err != nil {
		total, err := s.recount()
		return total, err
	}
	total, err := strconv.ParseInt(strings.TrimSpace(string(base)), 10, 64)
	if err != nil {
		return s.recount()
	}
	deltas, _ := os.ReadFile(s.usageLog())
	for _, line := range bytes.Split(deltas, []byte{'\n'}) {
		if n, err := strconv.ParseInt(string(line), 10, 64); err == nil {
			total += n
		}
	}
	return max(total, 0), nil
}

func (s *Store) recount() (int64, error) {
	f, err := os.OpenFile(s.usageLog(), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX); err != nil {
		return 0, err
	}
	var total int64
	if err := s.Walk(func(_ [32]byte, size int64) error { total += size; return nil }); err != nil {
		return 0, err
	}
	if err := os.WriteFile(s.usageBase(), []byte(strconv.FormatInt(total, 10)), 0o644); err != nil {
		return total, err
	}
	return total, f.Truncate(0)
}

func (s *Store) Prune(chunks map[[32]byte]int64) (n int, freed int64) {
	for h, size := range chunks {
		if os.Remove(s.path(h)) == nil {
			n++
			freed += size
		}
	}
	if freed > 0 {
		s.addUsage(-freed)
	}
	return n, freed
}
