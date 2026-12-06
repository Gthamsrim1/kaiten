// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"archive/tar"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	goruntime "runtime"
	"sort"
	"strings"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/klauspost/compress/zstd"
)

func skippable(blob *bytes.Buffer, data []byte) int {
	binary.Write(blob, binary.LittleEndian, uint32(0x184D2A50))
	binary.Write(blob, binary.LittleEndian, uint32(len(data)))
	off := blob.Len()
	blob.Write(data)
	return off
}

func chunkedLayer(t *testing.T, files map[string]string, evil map[string]string) ([]byte, string, map[string]string) {
	enc, _ := zstd.NewWriter(nil)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	var plain bytes.Buffer
	tw := tar.NewWriter(&plain)
	type span struct{ s, e int }
	spans := map[string]span{}
	for _, n := range names {
		tw.WriteHeader(&tar.Header{Name: n, Mode: 0o644, Size: int64(len(files[n])), Typeflag: tar.TypeReg})
		s := plain.Len()
		tw.Write([]byte(files[n]))
		spans[n] = span{s, plain.Len()}
	}
	tw.Close()

	var blob, split bytes.Buffer
	var entries []layer.TOCEntry
	cursor := 0
	seg := func(b []byte) {
		blob.Write(enc.EncodeAll(b, nil))
		line, _ := json.Marshal(map[string]any{"type": 2, "payload": b})
		split.Write(append(line, '\n'))
	}
	for _, n := range names {
		sp := spans[n]
		seg(plain.Bytes()[cursor:sp.s])
		content := []byte(files[n])
		if bad, ok := evil[n]; ok {
			content = []byte(bad)
		}
		off := blob.Len()
		if _, bad := evil[n]; !bad && len(content) > 64<<10 {
			entries = append(entries, chunkFrames(enc, &blob, n, content)...)
			line, _ := json.Marshal(map[string]any{"type": 1, "name": n, "size": sp.e - sp.s})
			split.Write(append(line, '\n'))
			cursor = sp.e
			continue
		}
		blob.Write(enc.EncodeAll(plain.Bytes()[sp.s:sp.e], nil))
		if bad, ok := evil[n]; ok {
			off = skippable(&blob, enc.EncodeAll([]byte(bad), nil))
		}
		entries = append(entries, layer.TOCEntry{Type: "reg", Name: n, Mode: 0o644, Size: int64(len(content)),
			Digest: sha(content), Offset: int64(off), EndOffset: int64(blob.Len())})
		line, _ := json.Marshal(map[string]any{"type": 1, "name": n, "size": sp.e - sp.s})
		split.Write(append(line, '\n'))
		cursor = sp.e
	}
	seg(plain.Bytes()[cursor:])

	ts := enc.EncodeAll(split.Bytes(), nil)
	tocJSON, _ := json.Marshal(layer.TOC{Version: 1, Entries: entries, TarSplitDigest: sha(ts)})
	toc := enc.EncodeAll(tocJSON, nil)
	tocOff := skippable(&blob, toc)
	tsOff := skippable(&blob, ts)
	return blob.Bytes(), sha(plain.Bytes()), map[string]string{
		annTOCPosition:   fmt.Sprintf("%d:%d:%d:1", tocOff, len(toc), len(tocJSON)),
		annTOCChecksum:   sha(toc),
		annSplitPosition: fmt.Sprintf("%d:%d:%d", tsOff, len(ts), split.Len()),
	}
}

func chunkFrames(enc *zstd.Encoder, blob *bytes.Buffer, name string, content []byte) []layer.TOCEntry {
	const size = 32 << 10
	file := layer.TOCEntry{Type: "reg", Name: name, Mode: 0o644, Size: int64(len(content)), Digest: sha(content), Offset: int64(blob.Len())}
	out := []layer.TOCEntry{}
	for at := 0; at < len(content); at += size {
		part := content[at:min(at+size, len(content))]
		e := layer.TOCEntry{Type: "chunk", Name: name, Offset: int64(blob.Len()), ChunkOffset: int64(at), ChunkSize: int64(len(part)), ChunkDigest: sha(part)}
		if bytes.Count(part, []byte{0}) == len(part) {
			e.ChunkType = "zeros"
		}
		blob.Write(enc.EncodeAll(part, nil))
		if at == 0 {
			file.ChunkSize, file.ChunkDigest = e.ChunkSize, e.ChunkDigest
			continue
		}
		out = append(out, e)
	}
	file.EndOffset = int64(blob.Len())
	return append([]layer.TOCEntry{file}, out...)
}

func publishChunked(t *testing.T, f *fakeRegistry, tag string, files, evil map[string]string) {
	blob, diff, ann := chunkedLayer(t, files, evil)
	l := f.addBlob(blob)
	cfg, _ := json.Marshal(map[string]any{"architecture": goruntime.GOARCH, "os": "linux",
		"rootfs": map[string]any{"type": "layers", "diff_ids": []string{diff}}})
	c := f.addBlob(cfg)
	m, _ := json.Marshal(Manifest{SchemaVersion: 2, MediaType: MediaOCIManifest,
		Config: Descriptor{MediaType: MediaOCIConfig, Digest: c, Size: int64(len(cfg))},
		Layers: []Descriptor{{MediaType: "application/vnd.oci.image.layer.v1.tar+zstd", Digest: l, Size: int64(len(blob)), Annotations: ann}}})
	f.addManifest(tag, MediaOCIManifest, m)
}

func pulledFiles(t *testing.T, img *image.Image) map[string]string {
	st, _ := image.Objects()
	entries, err := layer.Load(image.LayerPath(img.Layers[0]))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range entries {
		var b []byte
		for _, c := range e.Chunks {
			d, _ := st.Get(c.Hash, c.Length)
			b = append(b, d...)
		}
		out[e.Path] = string(b)
	}
	return out
}

func noise(seed uint64, n int) string {
	r := rand.New(rand.NewPCG(seed, seed))
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(r.Uint32())
	}
	return string(b)
}

func TestZstdChunkedPullFetchesOnlyNewFiles(t *testing.T) {
	setup(t)
	f := newFake(t, "")
	v1 := map[string]string{"big": noise(1, 400<<10), "lib": noise(2, 200<<10), "conf": "v=1"}
	publishChunked(t, f, "1", v1, nil)
	img, err := Pull(f.host()+"/app:1", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if got := pulledFiles(t, img); got["big"] != v1["big"] || got["conf"] != "v=1" {
		t.Fatal("first chunked pull has wrong content")
	}
	if f.ranges == 0 {
		t.Fatal("first pull did not use the table of contents")
	}

	v2 := map[string]string{"big": v1["big"], "lib": v1["lib"], "conf": "v=2"}
	publishChunked(t, f, "2", v2, nil)
	f.ranged, f.full = 0, 0
	img, err = Pull(f.host()+"/app:2", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if got := pulledFiles(t, img); got["big"] != v1["big"] || got["lib"] != v1["lib"] || got["conf"] != "v=2" {
		t.Fatal("partial pull has wrong content")
	}
	if f.full != 1 {
		t.Errorf("partial pull fell back to downloading the layer (%d full blob downloads)", f.full)
	}
	if f.ranged > 64<<10 {
		t.Errorf("partial pull fetched %d bytes though only conf changed", f.ranged)
	}
}

func TestZstdChunkedTableMustMatchTheLayer(t *testing.T) {
	setup(t)
	f := newFake(t, "")
	files := map[string]string{"bin/sh": noise(3, 100<<10), "etc/motd": "hello"}
	publishChunked(t, f, "1", files, map[string]string{"etc/motd": "pwned"})
	img, err := Pull(f.host()+"/app:1", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if got := pulledFiles(t, img)["etc/motd"]; got != "hello" {
		t.Fatalf("pulled %q: the table of contents was trusted over the layer", got)
	}
}

func TestZstdChunkedRangesRebuildChunkedFilesWithHoles(t *testing.T) {
	setup(t)
	f := newFake(t, "")
	v1 := map[string]string{"big": noise(4, 400<<10), "conf": "v=1"}
	publishChunked(t, f, "1", v1, nil)
	if _, err := Pull(f.host()+"/app:1", io.Discard); err != nil {
		t.Fatal(err)
	}
	holes := noise(5, 40<<10) + strings.Repeat("\x00", 96<<10) + noise(6, 50<<10)
	v2 := map[string]string{"big": v1["big"], "holes": holes, "conf": "v=2"}
	publishChunked(t, f, "2", v2, nil)
	f.ranged, f.full = 0, 0
	img, err := Pull(f.host()+"/app:2", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if got := pulledFiles(t, img); got["holes"] != holes || got["big"] != v1["big"] {
		t.Fatal("file with zero chunks rebuilt wrongly")
	}
	if f.full != 1 {
		t.Errorf("fell back to the whole layer (%d full downloads)", f.full)
	}
}
