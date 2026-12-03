// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package image

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/layer"
)

func setup(t *testing.T) {
	t.Helper()
	t.Setenv("KAITEN_ROOT", t.TempDir())
}

func files(t *testing.T, contents map[string]string) []layer.Entry {
	t.Helper()
	st, err := Objects()
	if err != nil {
		t.Fatal(err)
	}
	var out []layer.Entry
	for p, body := range contents {
		refs, size, err := layer.StoreChunks(strings.NewReader(body), st)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, layer.Entry{Path: p, Kind: layer.Reg, Mode: 0o644, Chunks: refs, Size: size})
	}
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestStoreAndTags(t *testing.T) {
	setup(t)
	img, err := NewLocal(nil, [][]layer.Entry{files(t, map[string]string{"a": "1"})}, Config{Cmd: []string{"sh"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := Tag("myimg:v1", img.ID); err != nil {
		t.Fatal(err)
	}
	Tag("docker.io/library/myimg:v2", img.ID)

	for _, q := range []string{"myimg:v1", "myimg:v2", img.ID, ShortID(img.ID), strings.TrimPrefix(img.ID, "sha256:")[:6]} {
		if got, err := Get(q); err != nil || got.ID != img.ID {
			t.Errorf("Get(%q) = %v", q, err)
		}
	}
	if _, err := Get("myimg:v3"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown tag: %v", err)
	}
	if _, err := Get("abc"); !errors.Is(err, ErrNotFound) {
		t.Errorf("short prefix: %v", err)
	}
	if got := TagsOf(img.ID); !reflect.DeepEqual(got, []string{"myimg:v1", "myimg:v2"}) {
		t.Errorf("tags %v", got)
	}
	if id, err := Untag("myimg:v1"); err != nil || id != img.ID {
		t.Errorf("untag: %s %v", id, err)
	}
	if _, err := Untag("myimg:v1"); err == nil {
		t.Error("untag twice succeeded")
	}
	if len(ShortID(img.ID)) != 12 {
		t.Errorf("short id %q", ShortID(img.ID))
	}
}

func TestNewLocalIsContentAddressed(t *testing.T) {
	setup(t)
	l := files(t, map[string]string{"app": "v1"})
	a, _ := NewLocal(nil, [][]layer.Entry{l}, Config{Env: []string{"A=1"}})
	b, _ := NewLocal(nil, [][]layer.Entry{l}, Config{Env: []string{"A=1"}})
	c, _ := NewLocal(nil, [][]layer.Entry{l}, Config{Env: []string{"A=2"}})
	if a.ID != b.ID || a.ID == c.ID {
		t.Errorf("ids: %s %s %s", a.ID, b.ID, c.ID)
	}
	child, _ := NewLocal(a, [][]layer.Entry{files(t, map[string]string{"extra": "x"})}, Config{})
	if len(child.Layers) != 2 || child.Layers[0] != a.Layers[0] || child.Size != a.Size+1 {
		t.Errorf("child %+v", child)
	}
	list, _ := List()
	if len(list) != 3 {
		t.Errorf("listed %d images", len(list))
	}

	tree, err := Tree(child)
	if err != nil {
		t.Fatal(err)
	}
	if layer.Lookup(tree, "app") == nil || layer.Lookup(tree, "extra") == nil {
		t.Error("merged tree is missing files")
	}
	if err := Remove(c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := Get(c.ID); err == nil {
		t.Error("removed image still found")
	}
}

func TestGC(t *testing.T) {
	setup(t)
	keep, _ := NewLocal(nil, [][]layer.Entry{files(t, map[string]string{"k": strings.Repeat("keep", 5000)})}, Config{})
	drop, _ := NewLocal(nil, [][]layer.Entry{files(t, map[string]string{"d": strings.Repeat("drop", 5000)})}, Config{})
	alias := LayerPath("sha256:" + strings.Repeat("ab", 32))
	os.Link(LayerPath(keep.Layers[0]), alias)
	logical, onDisk, _ := Usage()
	if logical != 40000 || onDisk == 0 {
		t.Errorf("usage %d/%d", logical, onDisk)
	}

	Remove(drop.ID)
	res, err := GC()
	if err != nil {
		t.Fatal(err)
	}
	if res.Layers != 1 || res.Chunks == 0 || res.Freed == 0 {
		t.Errorf("gc result %+v", res)
	}
	if !HasLayer(keep.Layers[0]) || HasLayer(drop.Layers[0]) {
		t.Error("gc removed the wrong layer")
	}
	if _, err := os.Stat(alias); err != nil {
		t.Error("gc deleted a hardlink alias of a used layer")
	}
	tree, _ := Tree(keep)
	st, _ := Objects()
	for _, c := range layer.Lookup(tree, "k").Entry.Chunks {
		if !st.Has(c.Hash) {
			t.Fatal("gc deleted a chunk still in use")
		}
	}
}

func TestOCIConfigAndTarball(t *testing.T) {
	setup(t)
	img, _ := NewLocal(nil, [][]layer.Entry{files(t, map[string]string{"f": "hello"})}, Config{Cmd: []string{"run"}})
	st, _ := Objects()
	for _, gz := range []bool{false, true} {
		tb, err := LayerTarball(img.Layers[0], st, gz)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(tb.File)
		sum := sha256.Sum256(data)
		if tb.Digest != "sha256:"+hex.EncodeToString(sum[:]) || tb.Size != int64(len(data)) {
			t.Errorf("gz=%v: digest/size do not match the file", gz)
		}
		if !gz && tb.DiffID != tb.Digest {
			t.Error("uncompressed tarball: diffID must equal the digest")
		}
		tb.Close()
		if _, err := os.Stat(tb.File.Name()); !os.IsNotExist(err) {
			t.Error("temporary tarball left behind")
		}
	}

	var cfg map[string]any
	json.Unmarshal(OCIConfig(img, []string{"sha256:x"}), &cfg)
	rootfs := cfg["rootfs"].(map[string]any)
	if cfg["os"] != "linux" || rootfs["type"] != "layers" || rootfs["diff_ids"].([]any)[0] != "sha256:x" {
		t.Errorf("config %v", cfg)
	}
}

func TestSaveLoadArchive(t *testing.T) {
	setup(t)
	img, _ := NewLocal(nil, [][]layer.Entry{files(t, map[string]string{"etc/x": "1"}), files(t, map[string]string{"bin/y": "22"})}, Config{Cmd: []string{"y"}})
	Tag("saved:1", img.ID)

	var buf bytes.Buffer
	if err := SaveArchive(&buf, []string{"saved:1"}); err != nil {
		t.Fatal(err)
	}
	members := map[string]bool{}
	tr := tar.NewReader(bytes.NewReader(buf.Bytes()))
	for h, err := tr.Next(); err == nil; h, err = tr.Next() {
		members[h.Name] = true
	}
	if !members["manifest.json"] || !members["index.json"] || !members["oci-layout"] || len(members) != 7 {
		t.Errorf("archive members %v", members)
	}

	t.Setenv("KAITEN_ROOT", t.TempDir())
	f := tempFile(t, buf.Bytes())
	imgs, err := LoadArchive(f)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := Get("saved:1")
	if len(imgs) != 1 || got == nil || got.Config.Cmd[0] != "y" || got.Size != 3 {
		t.Fatalf("loaded %+v", got)
	}
	tree, _ := Tree(got)
	if layer.Lookup(tree, "etc/x") == nil || layer.Lookup(tree, "bin/y") == nil {
		t.Error("loaded image lost files")
	}

	before := countFiles(t, "layers")
	if _, err := LoadArchive(f); err != nil {
		t.Fatal(err)
	}
	if after := countFiles(t, "layers"); after != before {
		t.Errorf("reload created %d layer files", after-before)
	}
}

func TestLoadOCILayoutArchive(t *testing.T) {
	setup(t)
	var layerTar bytes.Buffer
	tw := tar.NewWriter(&layerTar)
	tw.WriteHeader(&tar.Header{Name: "hello", Mode: 0o644, Size: 2, Typeflag: tar.TypeReg})
	tw.Write([]byte("hi"))
	tw.Close()
	diff := digest(layerTar.Bytes())
	cfg := []byte(`{"architecture":"amd64","os":"linux","config":{"Cmd":["cat","/hello"]},"rootfs":{"type":"layers","diff_ids":["` + diff + `"]}}`)
	cfgName := "blobs/sha256/" + strings.TrimPrefix(digest(cfg), "sha256:")
	layerName := "blobs/sha256/" + strings.TrimPrefix(diff, "sha256:")
	manifest, _ := json.Marshal([]map[string]any{{"Config": cfgName, "RepoTags": []string{"oci:latest"}, "Layers": []string{layerName}}})

	var archive bytes.Buffer
	aw := tar.NewWriter(&archive)
	for _, m := range []struct {
		name string
		data []byte
	}{{"oci-layout", []byte(`{"imageLayoutVersion":"1.0.0"}`)}, {layerName, layerTar.Bytes()}, {cfgName, cfg}, {"manifest.json", manifest}} {
		aw.WriteHeader(&tar.Header{Name: m.name, Mode: 0o644, Size: int64(len(m.data)), Typeflag: tar.TypeReg})
		aw.Write(m.data)
	}
	aw.Close()

	if _, err := LoadArchive(tempFile(t, archive.Bytes())); err != nil {
		t.Fatal(err)
	}
	img, err := Get("oci:latest")
	if err != nil || img.Config.Cmd[1] != "/hello" {
		t.Fatalf("loaded %+v %v", img, err)
	}
	if d, ok := LayerByDiffID(diff); !ok || d != img.Layers[0] {
		t.Error("diffID not remembered")
	}
	if _, err := LoadArchive(tempFile(t, []byte("not a tar"))); err == nil {
		t.Error("garbage archive accepted")
	}
}

func TestBlobIndex(t *testing.T) {
	setup(t)
	img, _ := NewLocal(nil, [][]layer.Entry{files(t, map[string]string{"f": "x"})}, Config{})
	d := img.Layers[0]
	if _, ok := LayerByDiffID("sha256:none"); ok {
		t.Error("unknown diffID found")
	}
	RememberDiffID("sha256:"+strings.Repeat("1", 64), "sha256:"+strings.Repeat("9", 64))
	if _, ok := LayerByDiffID("sha256:" + strings.Repeat("1", 64)); ok {
		t.Error("diffID of a missing layer remembered")
	}

	blob := "sha256:" + strings.Repeat("c", 64)
	RememberBlob(d, &Tarball{DiffID: "sha256:" + strings.Repeat("d", 64), Digest: blob, Size: 77}, "reg.example/app")
	b, ok := PushedBlob(d)
	diffID := b.DiffID
	if !ok || b.Digest != blob || b.Size != 77 || diffID != "sha256:"+strings.Repeat("d", 64) || b.Source != "reg.example/app" {
		t.Errorf("pushed blob %+v %v", b, ok)
	}
	if !HasLayer(blob) {
		t.Error("pushed blob digest is not an alias of the layer")
	}
	if l, ok := LayerByDiffID(diffID); !ok || l != d {
		t.Error("RememberBlob did not record the diffID")
	}
}

func digest(b []byte) string {
	s := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(s[:])
}

func tempFile(t *testing.T, data []byte) *os.File {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "archive")
	if err != nil {
		t.Fatal(err)
	}
	f.Write(data)
	t.Cleanup(func() { f.Close() })
	return f
}

func countFiles(t *testing.T, dir string) int {
	n := 0
	filepath.Walk(os.Getenv("KAITEN_ROOT")+"/"+dir, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			n++
		}
		return nil
	})
	return n
}

func TestLoadOCIOnlyArchive(t *testing.T) {
	setup(t)
	img, _ := NewLocal(nil, [][]layer.Entry{files(t, map[string]string{"a": "oci"})}, Config{Cmd: []string{"cat", "/a"}})
	Tag("ocionly:2", img.ID)
	var buf bytes.Buffer
	if err := SaveArchive(&buf, []string{"ocionly:2"}); err != nil {
		t.Fatal(err)
	}
	var stripped bytes.Buffer
	tr, tw := tar.NewReader(&buf), tar.NewWriter(&stripped)
	for h, err := tr.Next(); err == nil; h, err = tr.Next() {
		if h.Name != "manifest.json" {
			tw.WriteHeader(h)
			io.Copy(tw, tr)
		}
	}
	tw.Close()

	t.Setenv("KAITEN_ROOT", t.TempDir())
	imgs, err := LoadArchive(tempFile(t, stripped.Bytes()))
	if err != nil || len(imgs) != 1 {
		t.Fatalf("load OCI-only archive: %v", err)
	}
	got, err := Get("ocionly:2")
	if err != nil || got.ID != img.ID {
		t.Errorf("loaded %v, want the same image %s", err, img.ID)
	}
}
