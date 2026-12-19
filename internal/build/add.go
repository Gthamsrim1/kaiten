// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"bufio"
	"bytes"
	"compress/bzip2"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
)

var addClient = &http.Client{Timeout: 30 * time.Minute}

func addFromContext(ctx string, srcs []string, dst string, toDir bool) ([]layer.Entry, error) {
	var out []layer.Entry
	for _, src := range srcs {
		var entries []layer.Entry
		var err error
		switch {
		case strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://"):
			entries, err = addURL(src, dst, toDir)
		default:
			entries, err = addLocal(ctx, src, dst, toDir)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, entries...)
	}
	return out, nil
}

func addURL(src, dst string, toDir bool) ([]layer.Entry, error) {
	u, err := url.Parse(src)
	if err != nil {
		return nil, err
	}
	name := path.Base(u.Path)
	if name == "/" || name == "." || name == "" {
		if toDir {
			return nil, fmt.Errorf("ADD %s: cannot name the file; give a destination file name", src)
		}
		name = "download"
	}
	resp, err := addClient.Get(src)
	if err != nil {
		return nil, fmt.Errorf("ADD %s: %w", src, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ADD %s: %s", src, resp.Status)
	}
	os.MkdirAll(home.Path("tmp"), 0o755)
	dir, err := os.MkdirTemp(home.Path("tmp"), "add-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	_, err = io.Copy(f, resp.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, fmt.Errorf("ADD %s: %w", src, err)
	}
	entries, err := copyFromContext(dir, []string{name}, dst, toDir)
	for i := range entries {
		entries[i].Mode = 0o600
	}
	return entries, err
}

func addLocal(ctx, src, dst string, toDir bool) ([]layer.Entry, error) {
	matches, _ := filepath.Glob(filepath.Join(ctx, src))
	var plain []string
	var out []layer.Entry
	for _, m := range matches {
		if err := inContext(ctx, m); err != nil {
			return nil, fmt.Errorf("%s: %w", src, err)
		}
		entries, ok, err := extractArchive(m, dst)
		if err != nil {
			return nil, fmt.Errorf("ADD %s: %w", src, err)
		}
		if !ok {
			rel, _ := filepath.Rel(ctx, m)
			plain = append(plain, rel)
		}
		out = append(out, entries...)
	}
	if len(plain) > 0 || len(matches) == 0 {
		if len(matches) == 0 {
			plain = []string{src}
		}
		entries, err := copyFromContext(ctx, plain, dst, toDir)
		if err != nil {
			return nil, err
		}
		out = append(out, entries...)
	}
	return out, nil
}

func extractArchive(p, dst string) ([]layer.Entry, bool, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, false, nil
	}
	br := bufio.NewReaderSize(f, 1<<16)
	var r io.Reader
	if magic, _ := br.Peek(3); bytes.Equal(magic, []byte("BZh")) {
		r = bzip2.NewReader(br)
	} else if r, err = layer.Decompress(br); err != nil {
		return nil, false, nil
	}
	tr := bufio.NewReaderSize(r, 1<<16)
	if head, _ := tr.Peek(262); len(head) < 262 || string(head[257:262]) != "ustar" {
		return nil, false, nil
	}
	st, err := image.Objects()
	if err != nil {
		return nil, false, err
	}
	budget, err := image.NewBudget()
	if err != nil {
		return nil, false, err
	}
	entries, err := layer.FromTar(tr, st, budget)
	if err != nil {
		st.Discard()
		return nil, false, err
	}
	for i := range entries {
		entries[i].Path = layer.Clean(path.Join(dst, entries[i].Path))
		if entries[i].Kind == layer.Hardlink {
			entries[i].Link = layer.Clean(path.Join(dst, entries[i].Link))
		}
	}
	return entries, true, st.Sync()
}
