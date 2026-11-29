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

	"github.com/Gthamsrim1/kaiten/internal/image"
)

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

	m := Manifest{SchemaVersion: 2, MediaType: MediaOCIManifest}
	var diffIDs []string
	for _, d := range img.Layers {
		if diffID, blob, size, ok := image.PushedBlob(d); ok && c.hasBlob(blob) {
			fmt.Fprintf(out, "%s: Layer already exists\n", image.ShortID(blob))
			diffIDs = append(diffIDs, diffID)
			m.Layers = append(m.Layers, Descriptor{MediaType: MediaOCILayer, Digest: blob, Size: size})
			continue
		}
		t, err := image.LayerTarball(d, st, true)
		if err != nil {
			return err
		}
		err = c.uploadIfMissing(t.Digest, t.Size, t.File, out)
		if err == nil {
			image.RememberBlob(d, t)
		}
		t.Close()
		if err != nil {
			return err
		}
		diffIDs = append(diffIDs, t.DiffID)
		m.Layers = append(m.Layers, Descriptor{MediaType: MediaOCILayer, Digest: t.Digest, Size: t.Size})
	}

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

func (c *Client) hasBlob(digest string) bool {
	req, _ := http.NewRequest("HEAD", c.url("blobs/"+digest), nil)
	resp, err := c.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func (c *Client) uploadIfMissing(digest string, size int64, body io.Reader, out io.Writer) error {
	short := image.ShortID(digest)
	if c.hasBlob(digest) {
		fmt.Fprintf(out, "%s: Layer already exists\n", short)
		return nil
	}

	req, _ := http.NewRequest("POST", c.url("blobs/uploads/"), nil)
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		return httpError(resp, "start upload")
	}
	loc, err := resp.Request.URL.Parse(resp.Header.Get("Location"))
	if err != nil {
		return err
	}
	q := loc.Query()
	q.Set("digest", digest)
	loc.RawQuery = q.Encode()

	fmt.Fprintf(out, "%s: Pushing (%s)\n", short, HumanSize(size))
	req, _ = http.NewRequest("PUT", loc.String(), body)
	req.ContentLength = size
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err = c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		return httpError(resp, "upload "+short)
	}
	fmt.Fprintf(out, "%s: Pushed\n", short)
	return nil
}

func digestOf(b []byte) string {
	s := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(s[:])
}
