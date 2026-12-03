// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/image"
)

type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

func Push(img *image.Image, name string, out io.Writer) error {
	ref, err := image.ParseRef(name)
	if err != nil {
		return err
	}
	c := New(ref, true)
	st, err := image.Objects()
	if err != nil {
		return err
	}
	for _, d := range img.Layers {
		if b, ok := image.PushedBlob(d); ok {
			if reg, repo, ok := strings.Cut(b.Source, "/"); ok && reg == ref.Registry && repo != ref.Repo {
				c.extraScopes = append(c.extraScopes, "repository:"+repo+":pull")
			}
		}
	}
	out = &lockedWriter{w: out}
	layers := make([]Descriptor, len(img.Layers))
	diffIDs := make([]string, len(img.Layers))
	errs := make([]error, len(img.Layers))
	sem := make(chan struct{}, 3)
	var wg sync.WaitGroup
	for i, d := range img.Layers {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			layers[i], diffIDs[i], errs[i] = c.pushLayer(d, st, out)
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}

	m := Manifest{SchemaVersion: 2, MediaType: MediaOCIManifest, Layers: layers}
	cfg := image.OCIConfig(img, diffIDs)
	m.Config = Descriptor{MediaType: MediaOCIConfig, Digest: digestOf(cfg), Size: int64(len(cfg))}
	if err := c.uploadIfMissing(m.Config.Digest, m.Config.Size, bytes.NewReader(cfg), out); err != nil {
		return err
	}

	body, _ := json.Marshal(m)
	req, _ := http.NewRequest("PUT", c.url("manifests/"+ref.Reference()), bytes.NewReader(body))
	req.Header.Set("Content-Type", MediaOCIManifest)
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return httpError(resp, "push manifest")
	}
	fmt.Fprintf(out, "%s: digest: %s size: %d\n", ref.Reference(), digestOf(body), len(body))
	return nil
}

func (c *Client) pushLayer(d string, st *cas.Store, out io.Writer) (Descriptor, string, error) {
	if b, ok := image.PushedBlob(d); ok {
		desc := Descriptor{MediaType: MediaOCILayer, Digest: b.Digest, Size: b.Size}
		if strings.HasPrefix(b.MediaType, "application/vnd.oci.") {
			desc.MediaType = b.MediaType
		}
		if c.hasBlob(b.Digest) {
			fmt.Fprintf(out, "%s: Layer already exists\n", image.ShortID(b.Digest))
			return desc, b.DiffID, nil
		}
		if from, ok := c.mountable(b); ok && c.mount(b.Digest, from) {
			fmt.Fprintf(out, "%s: Mounted from %s\n", image.ShortID(b.Digest), from)
			return desc, b.DiffID, nil
		}
	}
	t, err := image.LayerTarball(d, st, true)
	if err != nil {
		return Descriptor{}, "", err
	}
	defer t.Close()
	if err := c.uploadIfMissing(t.Digest, t.Size, t.File, out); err != nil {
		return Descriptor{}, "", err
	}
	image.RememberBlob(d, t, c.ref.Registry+"/"+c.ref.Repo)
	return Descriptor{MediaType: MediaOCILayer, Digest: t.Digest, Size: t.Size}, t.DiffID, nil
}

func (c *Client) mountable(b image.Blob) (string, bool) {
	reg, repo, ok := strings.Cut(b.Source, "/")
	return repo, ok && reg == c.ref.Registry && repo != c.ref.Repo
}

func (c *Client) mount(digest, from string) bool {
	req, _ := http.NewRequest("POST", c.url("blobs/uploads/")+"?mount="+digest+"&from="+from, nil)
	resp, err := c.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusAccepted {
		if loc, err := resp.Request.URL.Parse(resp.Header.Get("Location")); err == nil {
			del, _ := http.NewRequest("DELETE", loc.String(), nil)
			if r, err := c.Do(del); err == nil {
				r.Body.Close()
			}
		}
	}
	return resp.StatusCode == http.StatusCreated
}

func (c *Client) hasBlob(digest string) bool {
	req, _ := http.NewRequest("HEAD", c.url("blobs/"+digest), nil)
	resp, err := c.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func digestOf(b []byte) string {
	s := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(s[:])
}
