// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package image

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func archiveClaiming(t *testing.T, diffID, content string) *os.File {
	t.Helper()
	var layerTar, archive bytes.Buffer
	tw := tar.NewWriter(&layerTar)
	tw.WriteHeader(&tar.Header{Name: "f", Mode: 0o644, Size: int64(len(content)), Typeflag: tar.TypeReg})
	tw.Write([]byte(content))
	tw.Close()
	if diffID == "" {
		diffID = digest(layerTar.Bytes())
	}
	cfg, _ := json.Marshal(map[string]any{"rootfs": map[string]any{"diff_ids": []string{diffID}}})
	manifest, _ := json.Marshal([]map[string]any{{"Config": "config.json", "RepoTags": []string{"x:1"}, "Layers": []string{"layer.tar"}}})
	aw := tar.NewWriter(&archive)
	for name, data := range map[string][]byte{"config.json": cfg, "manifest.json": manifest, "layer.tar": layerTar.Bytes()} {
		aw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(data)), Typeflag: tar.TypeReg})
		aw.Write(data)
	}
	aw.Close()
	return tempFile(t, archive.Bytes())
}

func TestLoadRejectsHostileDiffIDs(t *testing.T) {
	setup(t)
	victim := filepath.Join(t.TempDir(), "victim")
	os.WriteFile(victim, []byte("mine"), 0o600)
	if _, err := LoadArchive(archiveClaiming(t, "sha256:../../../../../../../../../.."+victim, "x")); err == nil {
		t.Error("loaded an archive with a path as its diff ID")
	}
	if b, _ := os.ReadFile(victim); string(b) != "mine" {
		t.Fatalf("load overwrote a file outside the store with %q", b)
	}

	claimed := "sha256:" + strings.Repeat("ab", 32)
	if _, err := LoadArchive(archiveClaiming(t, claimed, "poison")); err == nil || !strings.Contains(err.Error(), "diff ID") {
		t.Errorf("loaded a layer that does not match its diff ID: %v", err)
	}
	if _, ok := LayerByDiffID(claimed); ok {
		t.Error("a mismatched layer was indexed under the diff ID it claimed")
	}
	if _, err := LoadArchive(archiveClaiming(t, "", "honest")); err != nil {
		t.Errorf("honest archive: %v", err)
	}
}

func TestStorePathsIgnoreTraversal(t *testing.T) {
	setup(t)
	root := os.Getenv("KAITEN_ROOT")
	for _, d := range []string{"sha256:../../../x", "../../../x", "sha256:/etc/x"} {
		for _, p := range []string{LayerPath(d), PartialPath(d), pendingPath(d), StagingPath(d), indexPath("by-diff", d)} {
			if !strings.HasPrefix(p, root+"/") {
				t.Errorf("%q leads to %s", d, p)
			}
		}
		if CheckDigest(d) == nil {
			t.Errorf("%q accepted as a digest", d)
		}
	}
	if CheckDigest("sha256:"+strings.Repeat("0f", 32)) != nil {
		t.Error("valid digest rejected")
	}
}

func TestLoadStopsAtTheImageLimits(t *testing.T) {
	setup(t)
	t.Setenv("KAITEN_MAX_IMAGE_GB", "1")
	var plain bytes.Buffer
	tw := tar.NewWriter(&plain)
	tw.WriteHeader(&tar.Header{Name: "big", Mode: 0o644, Size: 2e9, Typeflag: tar.TypeReg})
	cfg, _ := json.Marshal(map[string]any{"rootfs": map[string]any{"diff_ids": []string{"sha256:" + strings.Repeat("ab", 32)}}})
	manifest, _ := json.Marshal([]map[string]any{{"Config": "config.json", "Layers": []string{"layer.tar"}}})
	var archive bytes.Buffer
	aw := tar.NewWriter(&archive)
	for name, data := range map[string][]byte{"config.json": cfg, "manifest.json": manifest, "layer.tar": plain.Bytes()} {
		aw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(data)), Typeflag: tar.TypeReg})
		aw.Write(data)
	}
	aw.Close()
	if _, err := LoadArchive(tempFile(t, archive.Bytes())); err == nil || !strings.Contains(err.Error(), "KAITEN_MAX_IMAGE_GB") {
		t.Errorf("loaded a layer above the limit: %v", err)
	}
}
