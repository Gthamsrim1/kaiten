// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"archive/tar"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/platform"
	"github.com/Gthamsrim1/kaiten/internal/progress"
	"github.com/klauspost/compress/gzip"
)

func layerBlob(t *testing.T, files map[string]string) (gz []byte, diffID string) {
	t.Helper()
	var plain bytes.Buffer
	tw := tar.NewWriter(&plain)
	for name, body := range files {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	tw.Close()
	var z bytes.Buffer
	zw := gzip.NewWriter(&z)
	zw.Write(plain.Bytes())
	zw.Close()
	return z.Bytes(), sha(plain.Bytes())
}

func publish(t *testing.T, f *fakeRegistry, repo, tag string, files map[string]string) string {
	gz, diff := layerBlob(t, files)
	l := f.addBlob(gz)
	cfg, _ := json.Marshal(map[string]any{
		"architecture": goruntime.GOARCH, "os": "linux", "config": map[string]any{"Cmd": []string{"/bin/app"}, "Env": []string{"A=1"}},
		"rootfs": map[string]any{"type": "layers", "diff_ids": []string{diff}},
	})
	c := f.addBlob(cfg)
	m, _ := json.Marshal(Manifest{SchemaVersion: 2, MediaType: MediaOCIManifest,
		Config: Descriptor{MediaType: MediaOCIConfig, Digest: c, Size: int64(len(cfg))},
		Layers: []Descriptor{{MediaType: MediaOCILayer, Digest: l, Size: int64(len(gz))}}})
	f.addManifest(tag, MediaOCIManifest, m)
	return c
}

func setup(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	t.Setenv("HOME", t.TempDir())
}

func TestPull(t *testing.T) {
	setup(t)
	f := newFake(t, "bearer")
	f.user = ""
	cfg := publish(t, f, "team/app", "1", map[string]string{"bin/app": "binary", "etc/conf": "x=1"})
	name := f.host() + "/team/app:1"

	img, err := Pull(name, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if img.ID != cfg || img.Config.Cmd[0] != "/bin/app" || img.Size != int64(len("binary")+len("x=1")) {
		t.Errorf("image %+v", img)
	}
	if got, _ := image.Get(name); got == nil || got.ID != img.ID {
		t.Error("pulled image not tagged")
	}
	tree, _ := image.Tree(img)
	if layer.Lookup(tree, "bin/app") == nil {
		t.Error("layer content missing")
	}

	before := f.layerGets()
	if _, err := Pull(name, io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := f.layerGets(); got != before {
		t.Errorf("re-pull downloaded %d layers", got-before)
	}
}

func TestPullSelectsPlatform(t *testing.T) {
	setup(t)
	f := newFake(t, "")
	publish(t, f, "multi", "amd", map[string]string{"which": "mine"})
	mine := sha(f.manifests["amd"])
	other, _ := json.Marshal(Manifest{SchemaVersion: 2, Config: Descriptor{Digest: "sha256:" + strings.Repeat("0", 64)}})
	otherDigest := f.addManifest("other", MediaOCIManifest, other)
	index, _ := json.Marshal(Manifest{SchemaVersion: 2, MediaType: MediaOCIIndex, Manifests: []Descriptor{
		{Digest: otherDigest, Platform: &Platform{OS: "linux", Architecture: "s390x"}},
		{Digest: mine, Platform: &Platform{OS: "linux", Architecture: goruntime.GOARCH, Variant: armVariant()}},
	}})
	f.addManifest("latest", MediaOCIIndex, index)

	img, err := Pull(f.host()+"/multi", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	tree, _ := image.Tree(img)
	if layer.Lookup(tree, "which") == nil {
		t.Error("wrong platform chosen")
	}

	only, _ := json.Marshal(Manifest{SchemaVersion: 2, MediaType: MediaOCIIndex, Manifests: []Descriptor{
		{Digest: otherDigest, Platform: &Platform{OS: "linux", Architecture: "s390x"}}}})
	f.addManifest("s390x-only", MediaOCIIndex, only)
	if _, err := Pull(f.host()+"/multi:s390x-only", io.Discard); err == nil || !strings.Contains(err.Error(), "no image for linux/") {
		t.Errorf("missing platform: %v", err)
	}
}

func TestPullRejectsCorruptData(t *testing.T) {
	setup(t)
	f := newFake(t, "")
	publish(t, f, "bad", "1", map[string]string{"a": "b"})
	for d, b := range f.blobs {
		if bytes.HasPrefix(b, []byte{0x1f, 0x8b}) {
			f.blobs[d] = append(b[:len(b):len(b)], 0)
		}
	}
	if _, err := Pull(f.host()+"/bad:1", io.Discard); err == nil || !strings.Contains(err.Error(), "digest") {
		t.Errorf("corrupt layer: %v", err)
	}

	v1, _ := json.Marshal(map[string]any{"schemaVersion": 1})
	f.addManifest("old", "application/json", v1)
	if _, err := Pull(f.host()+"/bad:old", io.Discard); err == nil || !strings.Contains(err.Error(), "schema") {
		t.Errorf("schema 1: %v", err)
	}
	if _, err := Pull(f.host()+"/bad:missing", io.Discard); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("missing tag: %v", err)
	}
}

func TestPushThenPull(t *testing.T) {
	setup(t)
	f := newFake(t, "bearer")
	saveDockerLogin(t, f.host(), "u", "p")

	st, _ := image.Objects()
	refs, size, _ := layer.StoreChunks(strings.NewReader("pushed content"), st)
	st.Flush()
	img, err := image.NewLocal(nil, [][]layer.Entry{{{Path: "data", Kind: layer.Reg, Mode: 0o644, Chunks: refs, Size: size}}}, image.Config{Cmd: []string{"cat", "/data"}})
	if err != nil {
		t.Fatal(err)
	}
	name := f.host() + "/me/pushed:v1"

	var out bytes.Buffer
	if err := Push(img, name, &out); err != nil {
		t.Fatal(err)
	}
	if f.uploads != 2 || !strings.Contains(out.String(), "Pushed") {
		t.Errorf("uploads %d, output %q", f.uploads, out.String())
	}
	out.Reset()
	if err := Push(img, name, &out); err != nil {
		t.Fatal(err)
	}
	if f.uploads != 2 || !strings.Contains(out.String(), "already exists") {
		t.Errorf("re-push uploaded again (%d): %q", f.uploads, out.String())
	}

	pulled, err := Pull(name, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if n := f.layerGets(); n != 0 {
		t.Errorf("pushed layer downloaded %d times on pull-back", n)
	}

	t.Setenv("KAITEN_ROOT", t.TempDir())
	pulled, err = Pull(name, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	tree, _ := image.Tree(pulled)
	n := layer.Lookup(tree, "data")
	st2, _ := image.Objects()
	data, _ := st2.Get(n.Entry.Chunks[0].Hash, n.Entry.Chunks[0].Length)
	if string(data) != "pushed content" || pulled.Config.Cmd[1] != "/data" {
		t.Errorf("round trip: %q %+v", data, pulled.Config)
	}
}

func TestAuthFailures(t *testing.T) {
	setup(t)
	f := newFake(t, "basic")
	publish(t, f, "private", "1", map[string]string{"a": "b"})
	if _, err := Pull(f.host()+"/private:1", io.Discard); err == nil || !strings.Contains(err.Error(), "kaiten login") {
		t.Errorf("basic auth without login: %v", err)
	}
	if _, err := SaveCredentials(f.host(), "u", "p"); err != nil {
		t.Fatal(err)
	}
	if _, err := Pull(f.host()+"/private:1", io.Discard); err != nil {
		t.Errorf("after login: %v", err)
	}
	if info, _ := os.Stat(authPath()); info.Mode().Perm() != 0o600 {
		t.Errorf("auth file mode %v", info.Mode())
	}
	RemoveCredentials(f.host())
	if u, _ := Credentials(f.host()); u != "" {
		t.Error("logout kept credentials")
	}

	b := newFake(t, "bearer")
	publish(t, b, "tok", "1", map[string]string{"a": "b"})
	saveDockerLogin(t, b.host(), "u", "wrong")
	if _, err := Pull(b.host()+"/tok:1", io.Discard); err != nil {
		t.Errorf("pull with rejected credentials did not fall back: %v", err)
	}
}

func TestEnsure(t *testing.T) {
	setup(t)
	f := newFake(t, "")
	publish(t, f, "e", "1", map[string]string{"a": "b"})
	name := f.host() + "/e:1"
	if _, err := Ensure(name, "never", io.Discard); !errors.Is(err, image.ErrNotFound) {
		t.Errorf("never: %v", err)
	}
	if _, err := Ensure(name, "missing", io.Discard); err != nil {
		t.Fatal(err)
	}
	before := len(f.gets)
	if _, err := Ensure(name, "missing", io.Discard); err != nil || len(f.gets) != before {
		t.Errorf("missing with a local copy fetched blobs: %v", err)
	}
	if _, err := Ensure(name, "never", io.Discard); err != nil {
		t.Errorf("never with a local copy: %v", err)
	}
}

func TestHelpers(t *testing.T) {
	scheme, p := parseChallenge(`Bearer realm="https://auth.docker.io/token",service="registry.docker.io",scope="repository:library/x:pull"`)
	if scheme != "bearer" || p["realm"] != "https://auth.docker.io/token" || p["service"] != "registry.docker.io" {
		t.Errorf("challenge %s %v", scheme, p)
	}
	for in, want := range map[string]string{"https://index.docker.io/v1/": image.DockerHub, "ghcr.io": "ghcr.io", "http://localhost:5000/x": "localhost:5000"} {
		if got := authKey(in); got != want {
			t.Errorf("authKey(%q) = %q", in, got)
		}
	}
	for n, want := range map[int64]string{999: "999B", 1500: "1.5kB", 69_100_000: "69.1MB", 2_500_000_000: "2.5GB"} {
		if got := HumanSize(n); got != want {
			t.Errorf("HumanSize(%d) = %s", n, got)
		}
	}
	if c := New(image.Ref{Registry: "ghcr.io", Repo: "a/b"}, true); c.scheme != "https" || c.scope != "pull,push" {
		t.Errorf("client %+v", c)
	}
}

func saveDockerLogin(t *testing.T, host, user, pass string) {
	t.Helper()
	dir := filepath.Join(os.Getenv("HOME"), ".docker")
	os.MkdirAll(dir, 0o700)
	auth := base64.StdEncoding.EncodeToString([]byte(user + ":" + pass))
	os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"auths":{"http://`+host+`":{"auth":"`+auth+`"}}}`), 0o600)
}

func TestCredentialsSkipDockerTokenEntries(t *testing.T) {
	setup(t)
	enc := func(u, p string) string { return base64.StdEncoding.EncodeToString([]byte(u + ":" + p)) }
	dir := t.TempDir()
	t.Setenv("DOCKER_CONFIG", dir)
	cfg := `{"auths":{` +
		`"https://index.docker.io/v1/access-token":{"auth":"` + enc("u", "jwt") + `"},` +
		`"https://index.docker.io/v1/":{"auth":"` + enc("u", "token") + `"},` +
		`"https://index.docker.io/v1/refresh-token":{"auth":"` + enc("u", "refresh") + `"}}}`
	os.WriteFile(filepath.Join(dir, "config.json"), []byte(cfg), 0o600)
	for range 20 {
		if u, p := Credentials("docker.io"); u != "u" || p != "token" {
			t.Fatalf("Credentials = %q, %q, want the registry entry from DOCKER_CONFIG", u, p)
		}
	}
}

func TestPruneDropsLayerRecordsOfRemovedImages(t *testing.T) {
	setup(t)
	f := newFake(t, "bearer")
	f.user = ""
	publish(t, f, "team/keep", "keep", map[string]string{"keep": "kept layer"})
	publish(t, f, "team/drop", "drop", map[string]string{"drop": "dropped layer"})
	keep, err := Pull(f.host()+"/team/keep:keep", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	drop, err := Pull(f.host()+"/team/drop:drop", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	records := func(kind string) int {
		paths, _ := filepath.Glob(filepath.Join(os.Getenv("KAITEN_ROOT"), "layers", kind, "*"))
		return len(paths)
	}
	if records("blobs") != 2 || records("by-diff") != 0 {
		t.Fatalf("after two pulls: %d blob and %d diff records", records("blobs"), records("by-diff"))
	}
	for _, img := range []*image.Image{keep, drop} {
		b, _ := image.PushedBlob(img.Layers[0])
		image.RememberDiffID(b.DiffID, img.Layers[0])
	}

	image.Untag(f.host() + "/team/drop:drop")
	image.Remove(drop.ID)
	if _, err := image.GC(); err != nil {
		t.Fatal(err)
	}
	if records("blobs") != 1 || records("by-diff") != 1 {
		t.Errorf("after prune: %d blob and %d diff records, want 1 each", records("blobs"), records("by-diff"))
	}
	b, ok := image.PushedBlob(keep.Layers[0])
	if !ok {
		t.Fatal("prune dropped the blob record of a kept image")
	}
	if _, ok := image.LayerByDiffID(b.DiffID); !ok {
		t.Error("prune dropped the diff record of a kept image")
	}
}

func TestEnsurePlatformKeepsTheNativeTag(t *testing.T) {
	setup(t)
	f := newFake(t, "")
	image1 := func(arch string) string {
		gz, diff := layerBlob(t, map[string]string{"arch": arch})
		cfg, _ := json.Marshal(map[string]any{"architecture": arch, "os": "linux", "rootfs": map[string]any{"type": "layers", "diff_ids": []string{diff}}})
		m, _ := json.Marshal(Manifest{SchemaVersion: 2, MediaType: MediaOCIManifest, Config: Descriptor{Digest: f.addBlob(cfg)},
			Layers: []Descriptor{{MediaType: MediaOCILayer, Digest: f.addBlob(gz)}}})
		return f.addManifest(arch, MediaOCIManifest, m)
	}
	index, _ := json.Marshal(Manifest{SchemaVersion: 2, MediaType: MediaOCIIndex, Manifests: []Descriptor{
		{Digest: image1(goruntime.GOARCH), Platform: &Platform{OS: "linux", Architecture: goruntime.GOARCH, Variant: armVariant()}},
		{Digest: image1("s390x"), Platform: &Platform{OS: "linux", Architecture: "s390x"}}}})
	f.addManifest("latest", MediaOCIIndex, index)
	name := f.host() + "/multi"
	mine, err := Pull(name, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	rep := progress.NewPullView(io.Discard, "x")
	defer rep.Stop()
	z := platform.Platform{Arch: "s390x"}
	other, err := EnsurePlatform(name, "missing", z, rep)
	if err != nil || other.Architecture != "s390x" {
		t.Fatalf("%+v %v", other, err)
	}
	if now, _ := image.Get(name); now.ID != mine.ID {
		t.Error("the other platform's image took over the tag")
	}
	before := f.layerGets()
	if again, err := EnsurePlatform(name, "never", z, rep); err != nil || again.ID != other.ID || f.layerGets() != before {
		t.Errorf("not reused: %v", err)
	}
	if _, err := EnsurePlatform(name, "missing", platform.Platform{Arch: "riscv64"}, rep); err == nil || !strings.Contains(err.Error(), "no image for linux/riscv64") {
		t.Errorf("missing platform: %v", err)
	}
	if _, err := EnsurePlatform(name+":s390x", "missing", platform.Platform{Arch: "riscv64"}, rep); err == nil || !strings.Contains(err.Error(), "it is for linux/s390x") {
		t.Errorf("single-platform image: %v", err)
	}
}
