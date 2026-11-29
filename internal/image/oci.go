// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package image

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"hash"
	"io"
	"os"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/klauspost/compress/gzip"
)

func OCIConfig(img *Image, diffIDs []string) []byte {
	cfg := map[string]any{
		"architecture": img.Architecture,
		"os":           "linux",
		"created":      img.Created.Format(time.RFC3339Nano),
		"config":       img.Config,
		"rootfs":       map[string]any{"type": "layers", "diff_ids": diffIDs},
		"history":      []map[string]string{{"created": img.Created.Format(time.RFC3339), "created_by": "kaiten"}},
	}
	data, _ := json.Marshal(cfg)
	return data
}

type Tarball struct {
	File   *os.File
	DiffID string
	Digest string
	Size   int64
}

func (t *Tarball) Close() {
	t.File.Close()
	os.Remove(t.File.Name())
}

func LayerTarball(digest string, st *cas.Store, gz bool) (*Tarball, error) {
	entries, err := layer.Load(LayerPath(digest))
	if err != nil {
		return nil, err
	}
	os.MkdirAll(home.Path("tmp"), 0o755)
	f, err := os.CreateTemp(home.Path("tmp"), "layer-")
	if err != nil {
		return nil, err
	}
	t := &Tarball{File: f}

	fileHash, tarHash := sha256.New(), sha256.New()
	counter := &countWriter{w: io.MultiWriter(f, fileHash)}
	var tarOut io.Writer = counter
	var zw *gzip.Writer
	if gz {
		zw = gzip.NewWriter(counter)
		tarOut = zw
	}
	if err := layer.WriteTar(tar.NewWriter(io.MultiWriter(tarOut, tarHash)), entries, st); err != nil {
		t.Close()
		return nil, err
	}
	if zw != nil {
		if err := zw.Close(); err != nil {
			t.Close()
			return nil, err
		}
	}
	t.DiffID, t.Digest, t.Size = sum(tarHash), sum(fileHash), counter.n
	_, err = f.Seek(0, io.SeekStart)
	return t, err
}

func sum(h hash.Hash) string { return "sha256:" + hex.EncodeToString(h.Sum(nil)) }

type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

type blobInfo struct {
	DiffID string
	Digest string
	Size   int64
}

func indexPath(kind, digest string) string {
	return home.Path("layers", kind, hexOf(digest))
}

func RememberDiffID(diffID, digest string) {
	if diffID == "" || !HasLayer(digest) {
		return
	}
	os.MkdirAll(home.Path("layers", "by-diff"), 0o755)
	os.WriteFile(indexPath("by-diff", diffID), []byte(digest), 0o644)
}

func LayerByDiffID(diffID string) (string, bool) {
	data, err := os.ReadFile(indexPath("by-diff", diffID))
	if err != nil || !HasLayer(string(data)) {
		return "", false
	}
	return string(data), true
}

func RememberBlob(digest string, t *Tarball) {
	os.MkdirAll(home.Path("layers", "blobs"), 0o755)
	home.WriteJSON(indexPath("blobs", digest), blobInfo{DiffID: t.DiffID, Digest: t.Digest, Size: t.Size})
	RememberDiffID(t.DiffID, digest)
	if t.Digest != digest && !HasLayer(t.Digest) {
		os.Link(LayerPath(digest), LayerPath(t.Digest))
	}
}

func PushedBlob(digest string) (diffID, blob string, size int64, ok bool) {
	var b blobInfo
	if home.ReadJSON(indexPath("blobs", digest), &b) != nil {
		return "", "", 0, false
	}
	return b.DiffID, b.Digest, b.Size, true
}
