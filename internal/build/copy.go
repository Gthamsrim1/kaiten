// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"bufio"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/registry"
)

func (b *Builder) copy(st *state, spec string, ctx string) error {
	var from, chown string
	var args []string
	for _, f := range strings.Fields(spec) {
		switch {
		case strings.HasPrefix(f, "--from="):
			from = strings.TrimPrefix(f, "--from=")
		case strings.HasPrefix(f, "--chown="):
			chown = strings.TrimPrefix(f, "--chown=")
		default:
			args = append(args, f)
		}
	}
	if len(args) < 2 {
		return fmt.Errorf("copy needs a source and a destination: %q", spec)
	}
	srcs, dst := args[:len(args)-1], args[len(args)-1]
	toDir := strings.HasSuffix(dst, "/") || len(srcs) > 1
	if !path.IsAbs(dst) {
		dst = path.Join("/", st.cfg.WorkingDir, dst)
	}

	var entries []layer.Entry
	var err error
	if from != "" {
		entries, err = b.copyFromImage(from, srcs, dst, toDir)
	} else {
		entries, err = copyFromContext(ctx, srcs, dst, toDir)
	}
	if err != nil {
		return err
	}
	if chown != "" || from == "" {
		uid, gid := parseChown(chown)
		for i := range entries {
			entries[i].UID, entries[i].GID = uid, gid
		}
	}
	return st.commitLayer(entries)
}

func (b *Builder) copyFromImage(from string, srcs []string, dst string, toDir bool) ([]layer.Entry, error) {
	var img *image.Image
	var err error
	if b.Recipes[from] != nil {
		img, err = b.Build(from)
	} else {
		img, err = registry.Ensure(from, b.Pull, b.Out)
	}
	if err != nil {
		return nil, err
	}
	tree, err := image.Tree(img)
	if err != nil {
		return nil, err
	}
	var out []layer.Entry
	for _, src := range srcs {
		n := layer.Lookup(tree, src)
		if n == nil {
			return nil, fmt.Errorf("%s: not found in %s", src, from)
		}
		target := dst
		if n.Children == nil && toDir {
			target = path.Join(dst, path.Base(src))
		}
		out = append(out, layer.Rebase(n, target)...)
	}
	return out, nil
}

func copyFromContext(ctx string, srcs []string, dst string, toDir bool) ([]layer.Entry, error) {
	st, err := image.Objects()
	if err != nil {
		return nil, err
	}
	ignore := loadIgnore(ctx)
	var out []layer.Entry

	for _, src := range srcs {
		matches, _ := filepath.Glob(filepath.Join(ctx, src))
		if len(matches) == 0 {
			return nil, fmt.Errorf("%s: no such file in the build context", src)
		}
		for _, m := range matches {
			info, err := os.Stat(m)
			if err != nil {
				return nil, err
			}
			target := dst
			if !info.IsDir() && toDir {
				target = path.Join(dst, filepath.Base(m))
			}
			entries, err := walkContext(ctx, m, target, ignore, st)
			if err != nil {
				return nil, err
			}
			out = append(out, entries...)
		}
	}
	return out, st.Sync()
}

func walkContext(ctx, root, dst string, ignore []string, st *cas.Store) ([]layer.Entry, error) {
	var out []layer.Entry
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		ctxRel, _ := filepath.Rel(ctx, p)
		if ctxRel != "." && ignored(ignore, filepath.ToSlash(ctxRel)) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		info, err := d.Info()
		if err != nil {
			return err
		}
		mode := uint32(info.Sys().(*syscall.Stat_t).Mode) & 0o7777
		e := layer.Entry{Path: layer.Clean(path.Join(dst, filepath.ToSlash(rel))), Mode: mode}

		switch {
		case d.IsDir():
			e.Kind = layer.Dir
		case d.Type()&fs.ModeSymlink != 0:
			e.Kind = layer.Symlink
			e.Link, err = os.Readlink(p)
		case d.Type().IsRegular():
			e.Kind = layer.Reg
			var f *os.File
			if f, err = os.Open(p); err == nil {
				e.Chunks, e.Size, err = layer.StoreChunks(f, st)
				f.Close()
			}
		default:
			return nil
		}
		out = append(out, e)
		return err
	})
	return out, err
}

func loadIgnore(ctx string) []string {
	for _, name := range []string{".kaitenignore", ".dockerignore"} {
		f, err := os.Open(filepath.Join(ctx, name))
		if err != nil {
			continue
		}
		defer f.Close()
		var pats []string
		s := bufio.NewScanner(f)
		for s.Scan() {
			p := strings.TrimSpace(s.Text())
			if p != "" && !strings.HasPrefix(p, "#") && !strings.HasPrefix(p, "!") {
				pats = append(pats, strings.Trim(path.Clean(p), "/"))
			}
		}
		return pats
	}
	return nil
}

func ignored(pats []string, rel string) bool {
	for _, p := range pats {
		candidates := []string{rel}
		if rest, ok := strings.CutPrefix(p, "**/"); ok {
			p = rest
			parts := strings.Split(rel, "/")
			for i := range parts {
				candidates = append(candidates, strings.Join(parts[i:], "/"))
			}
		}
		for _, c := range candidates {
			if ok, _ := path.Match(p, c); ok || strings.HasPrefix(c, p+"/") {
				return true
			}
		}
	}
	return false
}

func parseChown(s string) (uint32, uint32) {
	if s == "" {
		return 0, 0
	}
	u, g, ok := strings.Cut(s, ":")
	uid, _ := strconv.ParseUint(u, 10, 32)
	gid := uid
	if ok {
		gid, _ = strconv.ParseUint(g, 10, 32)
	}
	return uint32(uid), uint32(gid)
}
