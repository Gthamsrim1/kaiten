// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry_test

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/registry"
	"github.com/Gthamsrim1/kaiten/internal/zstdchunked"
	"github.com/klauspost/compress/zstd"
)

func chunkedSource(t *testing.T, files map[string]string) *image.Image {
	st, _ := image.Objects()
	entries := []layer.Entry{{Path: "etc", Kind: layer.Dir, Mode: 0o755},
		{Path: "etc/link", Kind: layer.Symlink, Link: "../big", Mode: 0o777},
		{Path: "etc/cfg", Kind: layer.Reg, Mode: 0o600, Xattrs: map[string][]byte{"user.k": []byte("v")}}}
	for _, name := range []string{"big", "empty", "small"} {
		refs, size, err := layer.StoreChunks(strings.NewReader(files[name]), st)
		if err != nil {
			t.Fatal(err)
		}
		entries = append(entries, layer.Entry{Path: name, Kind: layer.Reg, Mode: 0o644, Chunks: refs, Size: size})
	}
	st.Flush()
	img, err := image.NewLocal(nil, [][]layer.Entry{entries}, image.Config{Cmd: []string{"true"}})
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestZstdChunkedLayerDecodesToTheSameTar(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	img := chunkedSource(t, map[string]string{"big": registry.Noise(7, 700<<10), "small": "hi"})
	st, _ := image.Objects()
	plain, err := image.LayerTarball(img.Layers[0], st, false)
	if err != nil {
		t.Fatal(err)
	}
	defer plain.Close()
	chunked, err := zstdchunked.Layer(img.Layers[0], st)
	if err != nil {
		t.Fatal(err)
	}
	defer chunked.Close()
	want, _ := io.ReadAll(plain.File)
	dec, _ := zstd.NewReader(chunked.File)
	defer dec.Close()
	got, err := io.ReadAll(dec)
	if err != nil || !bytes.Equal(got, want) || chunked.DiffID != plain.DiffID {
		t.Fatalf("decoded %d bytes (%v), want the %d byte tar; diff ids %s %s", len(got), err, len(want), chunked.DiffID, plain.DiffID)
	}
}

func TestPushZstdChunkedStartsLazily(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	files := map[string]string{"big": registry.Noise(8, 900<<10), "small": "hello"}
	r := registry.NewTestRegistry(t)
	name := r.Host() + "/me/chunked:v1"
	if err := registry.PushAs(chunkedSource(t, files), name, true, io.Discard); err != nil {
		t.Fatal(err)
	}

	t.Setenv("KAITEN_ROOT", t.TempDir())
	img, err := registry.EnsureLazy(name, "missing", io.Discard)
	if err != nil || len(image.PartialLayers(img)) != 1 {
		t.Fatalf("run did not start the pushed image lazily: %v", err)
	}
	rd, byPath := remoteFiles(t, img)
	if got := readAll(t, rd, byPath["big"]); got != files["big"] {
		t.Fatal("lazy read of big differs")
	}
	if byPath["etc/link"].Link != "../big" || byPath["empty"].Size != 0 || string(byPath["etc/cfg"].Xattrs["user.k"]) != "v" {
		t.Fatal("metadata lost in the table of contents")
	}
	if _, err := registry.Pull(name, io.Discard); err != nil || image.IsPartial(img.Layers[0]) {
		t.Fatalf("finishing the lazy image: %v", err)
	}
	if got := pulled(t, img); got["big"] != files["big"] || got["small"] != files["small"] {
		t.Fatal("finished image differs")
	}

	t.Setenv("KAITEN_ROOT", t.TempDir())
	eager, err := registry.Pull(name, io.Discard)
	if err != nil || pulled(t, eager)["big"] != files["big"] {
		t.Fatalf("eager pull of the pushed image: %v", err)
	}
}
