// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cas

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

var ErrCorrupt = errors.New("chunk is corrupt (run `kaiten system check --repair`)")

func (s *Store) Verify(h [32]byte) error {
	raw, err := os.ReadFile(s.path(h))
	if err != nil {
		return err
	}
	data, err := decode(raw)
	if err != nil {
		return fmt.Errorf("chunk %x: %w: %v", h[:6], ErrCorrupt, err)
	}
	if sha256.Sum256(data) != h {
		return fmt.Errorf("chunk %x: %w", h[:6], ErrCorrupt)
	}
	return nil
}

func (s *Store) RemoveTemp() (n int, freed int64) {
	paths, _ := filepath.Glob(filepath.Join(s.dir, "*", ".tmp-*"))
	for _, p := range paths {
		if info, err := os.Stat(p); err == nil && os.Remove(p) == nil {
			n++
			freed += info.Size()
		}
	}
	return n, freed
}
