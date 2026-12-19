// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

func TreeSizes(dirs []string) []int64 {
	out := make([]int64, len(dirs))
	var denied []int
	args := []string{"size"}
	for i, dir := range dirs {
		var err error
		if out[i], err = treeSize(dir); err != nil {
			denied = append(denied, i)
			args = append(args, dir)
		}
	}
	if len(denied) == 0 {
		return out
	}
	r, w, err := os.Pipe()
	if err != nil {
		return out
	}
	defer r.Close()
	go func() {
		defer w.Close()
		HelperOut(w, NSCommand, args...)
	}()
	in := bufio.NewReader(r)
	for _, i := range denied {
		var n int64
		if _, err := fmt.Fscanln(in, &n); err != nil {
			break
		}
		out[i] = n
	}
	return out
}

func treeSize(dir string) (int64, error) {
	var n int64
	var denied error
	seen := map[uint64]bool{}
	filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrPermission) {
				denied = err
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		st := info.Sys().(*syscall.Stat_t)
		if st.Nlink > 1 {
			if seen[st.Ino] {
				return nil
			}
			seen[st.Ino] = true
		}
		n += min(st.Size, st.Blocks*512)
		return nil
	})
	return n, denied
}
