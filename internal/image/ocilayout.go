// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package image

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	goruntime "runtime"
	"strings"
)

type ociDescriptor struct {
	MediaType   string            `json:"mediaType"`
	Digest      string            `json:"digest"`
	Size        int64             `json:"size"`
	Annotations map[string]string `json:"annotations,omitempty"`
	Platform    *struct {
		OS           string `json:"os"`
		Architecture string `json:"architecture"`
	} `json:"platform,omitempty"`
}

type ociManifest struct {
	SchemaVersion int             `json:"schemaVersion"`
	MediaType     string          `json:"mediaType,omitempty"`
	Config        ociDescriptor   `json:"config"`
	Layers        []ociDescriptor `json:"layers"`
	Manifests     []ociDescriptor `json:"manifests,omitempty"`
}

const (
	ociIndexType    = "application/vnd.oci.image.index.v1+json"
	ociManifestType = "application/vnd.oci.image.manifest.v1+json"
)

func blobMember(digest string) string { return "blobs/sha256/" + hexOf(digest) }

func writeBlob(tw *tar.Writer, data []byte) (ociDescriptor, error) {
	s := sha256.Sum256(data)
	d := ociDescriptor{Digest: "sha256:" + hex.EncodeToString(s[:]), Size: int64(len(data))}
	return d, writeMember(tw, blobMember(d.Digest), d.Size, strings.NewReader(string(data)))
}

func writeOCIManifest(tw *tar.Writer, cfg ociDescriptor, layers []ociDescriptor, tags []string) ([]ociDescriptor, error) {
	cfg.MediaType = "application/vnd.oci.image.config.v1+json"
	data, _ := json.Marshal(ociManifest{SchemaVersion: 2, MediaType: ociManifestType, Config: cfg, Layers: layers})
	d, err := writeBlob(tw, data)
	if err != nil {
		return nil, err
	}
	d.MediaType = ociManifestType
	if len(tags) == 0 {
		return []ociDescriptor{d}, nil
	}
	var out []ociDescriptor
	for _, t := range tags {
		tagged := d
		tagged.Annotations = map[string]string{"io.containerd.image.name": t}
		if r, err := ParseRef(t); err == nil && r.Tag != "" {
			tagged.Annotations["org.opencontainers.image.ref.name"] = r.Tag
		}
		out = append(out, tagged)
	}
	return out, nil
}

func writeOCIIndex(tw *tar.Writer, manifests []ociDescriptor) error {
	layout := `{"imageLayoutVersion":"1.0.0"}`
	if err := writeMember(tw, "oci-layout", int64(len(layout)), strings.NewReader(layout)); err != nil {
		return err
	}
	data, _ := json.Marshal(ociManifest{SchemaVersion: 2, MediaType: ociIndexType, Manifests: manifests})
	return writeMember(tw, "index.json", int64(len(data)), strings.NewReader(string(data)))
}

func manifestFromIndex(small map[string][]byte) ([]archiveManifest, bool) {
	var index ociManifest
	if json.Unmarshal(small["index.json"], &index) != nil {
		return nil, false
	}
	byDigest := map[string]*archiveManifest{}
	var out []archiveManifest
	var walk func(ds []ociDescriptor, depth int)
	walk = func(ds []ociDescriptor, depth int) {
		for _, d := range pickPlatform(ds) {
			var m ociManifest
			if depth > 3 || json.Unmarshal(small[blobMember(d.Digest)], &m) != nil {
				continue
			}
			if len(m.Manifests) > 0 {
				walk(m.Manifests, depth+1)
				continue
			}
			name := d.Annotations["io.containerd.image.name"]
			if am, ok := byDigest[d.Digest]; ok {
				if name != "" {
					am.RepoTags = append(am.RepoTags, name)
				}
				continue
			}
			am := archiveManifest{Config: blobMember(m.Config.Digest)}
			for _, l := range m.Layers {
				am.Layers = append(am.Layers, blobMember(l.Digest))
			}
			if name != "" {
				am.RepoTags = []string{name}
			}
			out = append(out, am)
			byDigest[d.Digest] = &out[len(out)-1]
		}
	}
	walk(index.Manifests, 0)
	return out, len(out) > 0
}

func pickPlatform(ds []ociDescriptor) []ociDescriptor {
	var match []ociDescriptor
	for _, d := range ds {
		if d.Platform == nil || (d.Platform.OS == "linux" && d.Platform.Architecture == goruntime.GOARCH) {
			match = append(match, d)
		}
	}
	return match
}
