// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
)

type sourcesConfig struct {
	Mirrors map[string][]string `json:"mirrors"`
	Search  []string            `json:"search"`
	Verify  map[string]string   `json:"verify"`
}

func readSources() (sourcesConfig, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		dir = filepath.Join(os.Getenv("HOME"), ".config")
	}
	var cfg sourcesConfig
	file := filepath.Join(dir, "kaiten", "registries.json")
	if err := home.ReadJSON(file, &cfg); err != nil && !errors.Is(err, os.ErrNotExist) {
		return cfg, fmt.Errorf("%s: %w", file, err)
	}
	return cfg, nil
}

func candidates(name string) []string {
	first, _, found := strings.Cut(name, "/")
	cfg, _ := readSources()
	search := cfg.Search
	if (found && (strings.ContainsAny(first, ".:") || first == "localhost")) || len(search) == 0 {
		return []string{name}
	}
	out := make([]string, len(search))
	for i, reg := range search {
		out[i] = strings.TrimSuffix(reg, "/") + "/" + name
	}
	return out
}

func clients(ref image.Ref) []*Client {
	var out []*Client
	cfg, _ := readSources()
	for _, m := range cfg.Mirrors[ref.Registry] {
		c := New(ref, false)
		c.scheme = "https"
		if rest, ok := strings.CutPrefix(m, "http://"); ok {
			c.scheme, m = "http", rest
		}
		c.host = strings.TrimSuffix(strings.TrimPrefix(m, "https://"), "/")
		c.user, c.pass = Credentials(c.host)
		out = append(out, c)
	}
	return append(out, New(ref, false))
}

type resumable struct {
	c      *Client
	digest string
	body   io.ReadCloser
	n      int64
	tries  int
}

func (r *resumable) Read(p []byte) (int, error) {
	for {
		n, err := r.body.Read(p)
		r.n += int64(n)
		if err == nil || errors.Is(err, io.EOF) || n > 0 {
			return n, err
		}
		if r.tries++; r.tries > 5 {
			return 0, err
		}
		r.body.Close()
		time.Sleep(time.Duration(r.tries) * 200 * time.Millisecond)
		body, rerr := r.c.blobFrom(r.digest, r.n)
		if rerr != nil {
			return 0, fmt.Errorf("%w (resume at byte %d: %v)", err, r.n, rerr)
		}
		r.body = body
	}
}

func (r *resumable) Close() error { return r.body.Close() }

func (c *Client) blobFrom(digest string, offset int64) (io.ReadCloser, error) {
	req, _ := http.NewRequest("GET", c.url("blobs/"+digest), nil)
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	switch {
	case offset == 0 && resp.StatusCode == http.StatusOK, offset > 0 && resp.StatusCode == http.StatusPartialContent:
		return resp.Body, nil
	}
	defer resp.Body.Close()
	if offset > 0 && resp.StatusCode == http.StatusOK {
		return nil, errors.New("registry does not support resuming downloads")
	}
	return nil, httpError(resp, "blob "+image.ShortID(digest))
}
