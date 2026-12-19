// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/layer"
)

func saveTree(dir, file, chunks string) error {
	st, err := cas.Open(chunks)
	if err != nil {
		return err
	}
	entries, err := layer.FromDir(dir, st)
	if err != nil {
		return err
	}
	if err := st.Sync(); err != nil {
		return err
	}
	return layer.Save(file, entries)
}

func restoreTree(file, dir, chunks string) error {
	st, err := cas.Open(chunks)
	if err != nil {
		return err
	}
	entries, err := layer.Load(file)
	if err != nil {
		return err
	}
	return layer.Extract(entries, dir, st)
}
