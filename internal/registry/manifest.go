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

	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/platform"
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
	MediaType   string            `json:"mediaType"`
	Digest      string            `json:"digest"`
	Size        int64             `json:"size"`
	Platform    *Platform         `json:"platform,omitempty"`
	Annotations map[string]string `json:"annotations,omitempty"`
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
	c.top = digest
	if err != nil || len(m.Manifests) == 0 {
		return m, digest, err
	}

	if d, ok := pickPlatform(m.Manifests, c.wanted()); ok {
		return c.manifest(d.Digest)
	}
	var offered []string
	for _, d := range m.Manifests {
		if p := d.Platform; p != nil && p.OS != "unknown" {
			offered = append(offered, strings.TrimSuffix(p.OS+"/"+p.Architecture+"/"+p.Variant, "/"))
		}
	}
	return nil, "", fmt.Errorf("%s has no image for %s (it offers %s)", c.ref, c.target(), strings.Join(offered, ", "))
}

func (c *Client) target() platform.Platform {
	if c.platform != nil {
		return *c.platform
	}
	return platform.Platform{Arch: goruntime.GOARCH}
}

func (c *Client) wanted() []Platform {
	switch p := c.target(); {
	case c.platform == nil:
		return compatiblePlatforms(p.Arch, armVariant())
	case p.Arch == "arm":
		return compatiblePlatforms(p.Arch, p.Variant)
	default:
		return []Platform{{Architecture: p.Arch, Variant: p.Variant}}
	}
}

func compatiblePlatforms(arch, variant string) []Platform {
	switch arch {
	case "amd64":
		return []Platform{{Architecture: "amd64"}, {Architecture: "386"}}
	case "arm64":
		return []Platform{{Architecture: "arm64", Variant: variant}, {Architecture: "arm", Variant: "v8"}, {Architecture: "arm", Variant: "v7"},
			{Architecture: "arm", Variant: "v6"}, {Architecture: "arm", Variant: "v5"}}
	case "arm":
		out := []Platform{}
		for _, v := range []string{"v7", "v6", "v5"} {
			if variant == "" || v <= variant {
				out = append(out, Platform{Architecture: "arm", Variant: v})
			}
		}
		return out
	}
	return []Platform{{Architecture: arch, Variant: variant}}
}

func pickPlatform(ds []Descriptor, wants []Platform) (Descriptor, bool) {
	for _, want := range wants {
		for _, d := range ds {
			p := d.Platform
			if p != nil && p.OS == "linux" && p.Architecture == want.Architecture && (p.Variant == "" || want.Variant == "" || p.Variant == want.Variant) {
				return d, true
			}
		}
	}
	return Descriptor{}, false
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
	if strings.Contains(ref, ":") && ref != digest {
		return nil, "", fmt.Errorf("manifest %s: the registry returned %s instead of %s", c.ref, digest, ref)
	}

	var m Manifest
	if err := json.Unmarshal(body, &m); err != nil {
		return nil, "", fmt.Errorf("manifest %s: %w", c.ref, err)
	}
	if m.SchemaVersion != 2 {
		return nil, "", fmt.Errorf("%s: unsupported manifest schema %d", c.ref, m.SchemaVersion)
	}
	for _, d := range append([]Descriptor{m.Config}, m.Layers...) {
		if err := image.CheckDigest(d.Digest); err != nil && len(m.Manifests) == 0 {
			return nil, "", fmt.Errorf("manifest %s: %w", c.ref, err)
		}
	}
	return &m, digest, nil
}

func (c *Client) Blob(digest string) (io.ReadCloser, error) {
	body, err := c.blobFrom(digest, 0)
	if err != nil {
		return nil, err
	}
	return &resumable{c: c, digest: digest, body: body}, nil
}

func armVariant() string {
	if goruntime.GOARCH == "arm64" {
		return "v8"
	}
	return ""
}
