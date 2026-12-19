// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
	"github.com/Gthamsrim1/kaiten/internal/passwd"
	"github.com/Gthamsrim1/kaiten/internal/platform"
)

func (b *Builder) copy(st *state, spec string, ctx string, add bool) (bool, error) {
	var from, chown string
	var chmod *uint32
	var args []string
	for _, f := range strings.Fields(spec) {
		switch {
		case strings.HasPrefix(f, "--from="):
			from = strings.TrimPrefix(f, "--from=")
		case strings.HasPrefix(f, "--chown="):
			chown = strings.TrimPrefix(f, "--chown=")
		case strings.HasPrefix(f, "--chmod="):
			mode, err := strconv.ParseUint(strings.TrimPrefix(f, "--chmod="), 8, 12)
			if err != nil {
				return false, fmt.Errorf("%s: want an octal mode such as 755", f)
			}
			m := uint32(mode)
			chmod = &m
		default:
			args = append(args, f)
		}
	}
	if len(args) < 2 {
		return false, fmt.Errorf("copy needs a source and a destination: %q", spec)
	}
	srcs, dst := args[:len(args)-1], args[len(args)-1]
	last := dst[strings.LastIndex(dst, "/")+1:]
	toDir := strings.HasSuffix(dst, "/") || last == "." || last == ".." || len(srcs) > 1
	if !path.IsAbs(dst) {
		dst = path.Join("/", st.cfg.WorkingDir, dst)
	}

	var entries []layer.Entry
	var err error
	if from != "" {
		src, err := b.source(from, st.platform)
		if err != nil {
			return false, err
		}
		key := copyKey(st, spec, src.ID)
		if !b.NoCache {
			if img, err := cacheGet(key); err == nil {
				st.img = img
				return true, nil
			}
		}
		if entries, err = copyFromImage(src, from, srcs, dst, toDir); err != nil {
			return false, err
		}
		if chown != "" {
			uid, gid, err := resolveChown(st, chown)
			if err != nil {
				return false, err
			}
			for i := range entries {
				entries[i].UID, entries[i].GID = uid, gid
			}
		}
		applyMode(entries, chmod)
		existed, err := st.commitLayer(entries)
		if err != nil {
			return false, err
		}
		return existed, cachePut(key, st.img.ID)
	} else if add {
		entries, err = addFromContext(ctx, srcs, dst, toDir)
	} else {
		entries, err = copyFromContext(ctx, srcs, dst, toDir)
	}
	if err != nil {
		return false, err
	}
	if chown != "" || from == "" {
		uid, gid, err := resolveChown(st, chown)
		if err != nil {
			return false, err
		}
		for i := range entries {
			entries[i].UID, entries[i].GID = uid, gid
		}
	}
	applyMode(entries, chmod)
	return st.commitLayer(entries)
}

func applyMode(entries []layer.Entry, mode *uint32) {
	for i := range entries {
		if mode != nil && entries[i].Kind != layer.Symlink {
			entries[i].Mode = *mode
		}
	}
}

func (b *Builder) source(from string, p platform.Platform) (*image.Image, error) {
	if b.recipe(from) != nil {
		return b.nested(from)
	}
	return b.pull(from, p)
}

func copyKey(st *state, spec, source string) string {
	var parent string
	if st.img != nil {
		parent = st.img.ID
	} else if !st.platform.Native() {
		parent = st.platform.String()
	}
	data, _ := json.Marshal([]any{"copy", parent, source, spec, st.cfg})
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func copyFromImage(img *image.Image, from string, srcs []string, dst string, toDir bool) ([]layer.Entry, error) {
	if err := image.Complete(img); err != nil {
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
		if rel := filepath.Clean(src); rel == ".." || strings.HasPrefix(rel, "../") {
			return nil, fmt.Errorf("%s: forbidden path outside the build context", src)
		}
		matches, _ := filepath.Glob(filepath.Join(ctx, src))
		if len(matches) == 0 {
			return nil, fmt.Errorf("%s: no such file in the build context", src)
		}
		for _, m := range matches {
			if err := inContext(ctx, m); err != nil {
				return nil, fmt.Errorf("%s: %w", src, err)
			}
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

func inContext(ctx, p string) error {
	if filepath.Clean(p) == filepath.Clean(ctx) {
		return nil
	}
	root, err := filepath.EvalSymlinks(ctx)
	if err != nil {
		return err
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(p))
	if err != nil {
		return err
	}
	if rel, err := filepath.Rel(root, dir); err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return fmt.Errorf("forbidden path outside the build context (through a symlink to %s)", dir)
	}
	return nil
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

func resolveChown(st *state, spec string) (uint32, uint32, error) {
	if spec == "" {
		return 0, 0, nil
	}
	user, group, hasGroup := strings.Cut(spec, ":")
	if !hasGroup {
		group = user
	}
	uid, uerr := strconv.ParseUint(user, 10, 32)
	gid, gerr := strconv.ParseUint(group, 10, 32)
	if uerr == nil && gerr == nil {
		return uint32(uid), uint32(gid), nil
	}

	if st.img == nil {
		return 0, 0, fmt.Errorf("--chown=%s: names need /etc/passwd, and this image is empty", spec)
	}
	pw, err := readImageFile(st.img, "etc/passwd")
	if err != nil {
		return 0, 0, fmt.Errorf("--chown=%s: %w", spec, err)
	}
	gr, _ := readImageFile(st.img, "etc/group")
	u, err := passwd.LookupData(pw, gr, user+":"+group)
	if err != nil && !hasGroup {
		u, err = passwd.LookupData(pw, gr, user)
	}
	if err != nil {
		return 0, 0, fmt.Errorf("--chown=%s: %w", spec, err)
	}
	return u.UID, u.GID, nil
}

func readImageFile(img *image.Image, p string) ([]byte, error) {
	if err := image.Complete(img); err != nil {
		return nil, err
	}
	tree, err := image.Tree(img)
	if err != nil {
		return nil, err
	}
	n := layer.Lookup(tree, p)
	for hops := 0; n != nil && n.Entry.Kind == layer.Symlink && hops < 8; hops++ {
		target := n.Entry.Link
		if !path.IsAbs(target) {
			target = path.Join(path.Dir("/"+p), target)
		}
		p = target
		n = layer.Lookup(tree, p)
	}
	if n == nil || n.Entry.Kind != layer.Reg {
		return nil, fmt.Errorf("/%s not found in the image", strings.TrimPrefix(p, "/"))
	}
	st, err := image.Objects()
	if err != nil {
		return nil, err
	}
	var out []byte
	for _, c := range n.Entry.Chunks {
		data, err := st.Get(c.Hash, c.Length)
		if err != nil {
			return nil, err
		}
		out = append(out, data...)
	}
	return out, nil
}
