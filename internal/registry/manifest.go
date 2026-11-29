// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	goruntime "runtime"
	"strings"
)

const (
	MediaOCIIndex      = "application/vnd.oci.image.index.v1+json"
	MediaOCIManifest   = "application/vnd.oci.image.manifest.v1+json"
	MediaOCIConfig     = "application/vnd.oci.image.config.v1+json"
	MediaOCILayer      = "application/vnd.oci.image.layer.v1.tar+gzip"
	MediaDockerList    = "application/vnd.docker.distribution.manifest.list.v2+json"
	MediaDockerManifst = "application/vnd.docker.distribution.manifest.v2+json"
)

type Descriptor struct {
	MediaType string    `json:"mediaType"`
	Digest    string    `json:"digest"`
	Size      int64     `json:"size"`
	Platform  *Platform `json:"platform,omitempty"`
}

type Platform struct {
	Architecture string `json:"architecture"`
	OS           string `json:"os"`
	Variant      string `json:"variant,omitempty"`
}

type Manifest struct {
	SchemaVersion int          `json:"schemaVersion"`
	MediaType     string       `json:"mediaType,omitempty"`
	Config        Descriptor   `json:"config,omitempty"`
	Layers        []Descriptor `json:"layers,omitempty"`
	Manifests     []Descriptor `json:"manifests,omitempty"`
}

func (c *Client) Resolve() (*Manifest, string, error) {
	m, digest, err := c.manifest(c.ref.Reference())
	if err != nil || len(m.Manifests) == 0 {
		return m, digest, err
	}

	want := Platform{OS: "linux", Architecture: goruntime.GOARCH, Variant: armVariant()}
	for _, d := range m.Manifests {
		p := d.Platform
		if p != nil && p.OS == want.OS && p.Architecture == want.Architecture && (want.Variant == "" || p.Variant == want.Variant) {
			return c.manifest(d.Digest)
		}
	}
	return nil, "", fmt.Errorf("%s has no image for linux/%s", c.ref, want.Architecture)
}

func (c *Client) manifest(ref string) (*Manifest, string, error) {
	req, _ := http.NewRequest("GET", c.url("manifests/"+ref), nil)
	req.Header.Set("Accept", strings.Join([]string{MediaOCIIndex, MediaDockerList, MediaOCIManifest, MediaDockerManifst}, ", "))

	resp, err := c.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", httpError(resp, "manifest "+c.ref.String())
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(body)
	digest := "sha256:" + hex.EncodeToString(sum[:])

	var m Manifest
	if err := json.Unmarshal(body, &m); err != nil {
		return nil, "", fmt.Errorf("manifest %s: %w", c.ref, err)
	}
	if m.SchemaVersion != 2 {
		return nil, "", fmt.Errorf("%s: unsupported manifest schema %d", c.ref, m.SchemaVersion)
	}
	return &m, digest, nil
}

func (c *Client) Blob(digest string) (io.ReadCloser, error) {
	req, _ := http.NewRequest("GET", c.url("blobs/"+digest), nil)
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		return nil, httpError(resp, "blob "+digest[:19])
	}
	return resp.Body, nil
}

func armVariant() string {
	if goruntime.GOARCH == "arm64" {
		return "v8"
	}
	return ""
}
