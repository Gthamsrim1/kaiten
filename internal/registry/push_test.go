// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"bytes"
	"crypto/rand"
	"io"
	"strings"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
)

func localImage(t *testing.T, files ...[]byte) *image.Image {
	t.Helper()
	st, _ := image.Objects()
	var layers [][]layer.Entry
	for i, data := range files {
		refs, size, err := layer.StoreChunks(bytes.NewReader(data), st)
		if err != nil {
			t.Fatal(err)
		}
		layers = append(layers, []layer.Entry{{Path: "f" + string(rune('a'+i)), Kind: layer.Reg, Mode: 0o644, Chunks: refs, Size: size}})
	}
	st.Flush()
	img, err := image.NewLocal(nil, layers, image.Config{Cmd: []string{"true"}})
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestPushUploadsLargeLayersInChunks(t *testing.T) {
	setup(t)
	defer func(n int64) { uploadChunk = n }(uploadChunk)
	uploadChunk = 64 << 10
	f := newFake(t, "")
	noise := make([]byte, 300<<10)
	rand.Read(noise)
	img := localImage(t, noise, []byte("small"), []byte("other"))
	name := f.host() + "/me/big:v1"
	if err := Push(img, name, io.Discard); err != nil {
		t.Fatal(err)
	}
	if f.patches < 4 {
		t.Errorf("large layer sent in %d chunks", f.patches)
	}
	pulled, err := Pull(name, io.Discard)
	if err != nil || len(pulled.Layers) != 3 {
		t.Fatalf("pull after chunked push: %v", err)
	}
}

func TestPushMountsLayersFromAnotherRepository(t *testing.T) {
	setup(t)
	f := newFake(t, "")
	f.strict = true
	img := localImage(t, []byte("shared base"))
	var out bytes.Buffer
	if err := Push(img, f.host()+"/team/one:v1", &out); err != nil {
		t.Fatal(err)
	}
	uploads := f.uploads
	out.Reset()
	if err := Push(img, f.host()+"/team/two:v1", &out); err != nil {
		t.Fatal(err)
	}
	if f.mounts != 1 || !strings.Contains(out.String(), "Mounted from team/one") {
		t.Errorf("mounts %d, output %q", f.mounts, out.String())
	}
	if f.uploads-uploads != 1 {
		t.Errorf("second push started %d uploads, want 1 for the config", f.uploads-uploads)
	}
	if _, err := Pull(f.host()+"/team/two:v1", io.Discard); err != nil {
		t.Errorf("pull mounted image: %v", err)
	}
}
