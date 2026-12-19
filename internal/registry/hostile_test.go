// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/image"
)

func publishConfig(t *testing.T, f *fakeRegistry, tag string, diffIDs []string) string {
	t.Helper()
	gz, _ := layerBlob(t, map[string]string{"f": tag})
	cfg, _ := json.Marshal(map[string]any{"architecture": goruntime.GOARCH, "os": "linux",
		"rootfs": map[string]any{"type": "layers", "diff_ids": diffIDs}})
	m, _ := json.Marshal(Manifest{SchemaVersion: 2, MediaType: MediaOCIManifest,
		Config: Descriptor{Digest: f.addBlob(cfg)}, Layers: []Descriptor{{MediaType: MediaOCILayer, Digest: f.addBlob(gz)}}})
	return f.addManifest(tag, MediaOCIManifest, m)
}

func TestPullRejectsTraversalInDigests(t *testing.T) {
	setup(t)
	f := newFake(t, "")
	victim := filepath.Join(t.TempDir(), "authorized_keys")
	os.WriteFile(victim, []byte("ssh-ed25519 mine"), 0o600)
	publishConfig(t, f, "diff", []string{"sha256:../../../../../../../../../.." + victim})
	if _, err := Pull(f.host()+"/app:diff", io.Discard); err == nil || !strings.Contains(err.Error(), "invalid digest") {
		t.Errorf("traversal in diff_ids: %v", err)
	}
	if b, _ := os.ReadFile(victim); string(b) != "ssh-ed25519 mine" {
		t.Fatalf("pull overwrote a file outside the store with %q", b)
	}
	m, _ := json.Marshal(Manifest{SchemaVersion: 2, Config: Descriptor{Digest: sha(nil)}, Layers: []Descriptor{{Digest: "sha256:../../x"}}})
	f.addManifest("layer", MediaOCIManifest, m)
	if _, err := Pull(f.host()+"/app:layer", io.Discard); err == nil || !strings.Contains(err.Error(), "invalid digest") {
		t.Errorf("traversal in a layer digest: %v", err)
	}
}

func TestUnverifiedDiffIDsAreNotIndexed(t *testing.T) {
	setup(t)
	f := newFake(t, "")
	claimed := "sha256:" + strings.Repeat("ab", 32)
	publishConfig(t, f, "liar", []string{claimed})
	if _, err := Pull(f.host()+"/app:liar", io.Discard); err != nil {
		t.Fatal(err)
	}
	if d, ok := image.LayerByDiffID(claimed); ok {
		t.Errorf("layer %s is indexed under a diff ID nobody checked", d)
	}
}

func TestPullEnforcesManifestDigests(t *testing.T) {
	setup(t)
	f := newFake(t, "")
	_, diff := layerBlob(t, map[string]string{"f": "good"})
	good := publishConfig(t, f, "good", []string{diff})
	if _, err := Pull(f.host()+"/app@"+good, io.Discard); err != nil {
		t.Fatalf("pull by digest: %v", err)
	}
	evil := publishConfig(t, f, "evil", []string{diff})
	index, _ := json.Marshal(Manifest{SchemaVersion: 2, MediaType: MediaOCIIndex, Manifests: []Descriptor{
		{Digest: good, Platform: &Platform{OS: "linux", Architecture: goruntime.GOARCH}}}})
	top := f.addManifest("index", MediaOCIIndex, index)
	key, pub := newKey(t)
	sign(t, f, key, "app", top, top)
	writeSources(t, `{"verify":{"`+f.host()+`/app":"`+pub+`"}}`)
	if _, err := Pull(f.host()+"/app:index", io.Discard); err != nil {
		t.Fatalf("pull of a signed index: %v", err)
	}
	f.manifests[good] = f.manifests[evil]
	for _, ref := range []string{"/app@" + good, "/app:index"} {
		if _, err := Pull(f.host()+ref, io.Discard); err == nil || !strings.Contains(err.Error(), "instead of") {
			t.Errorf("%s accepted a substituted manifest: %v", ref, err)
		}
	}
}

func TestMalformedSourcesFailClosed(t *testing.T) {
	setup(t)
	f := newFake(t, "")
	publish(t, f, "app", "1", map[string]string{"a": "b"})
	writeSources(t, `{"verify":{"`+f.host()+`/app":"/key.pub"},}`)
	if _, err := Pull(f.host()+"/app:1", io.Discard); err == nil || !strings.Contains(err.Error(), "registries.json") {
		t.Errorf("a malformed registries.json disabled signature checks: %v", err)
	}
}

func TestChunkedPullDoesNotPoisonTheFileIndex(t *testing.T) {
	setup(t)
	f := newFake(t, "")
	genuine, malicious := noise(1, 40<<10), noise(2, 40<<10)
	publishChunked(t, f, "evil", map[string]string{"lib.so": malicious}, map[string]string{"lib.so": genuine})
	if _, err := Pull(f.host()+"/app:evil", io.Discard); err != nil {
		t.Fatal(err)
	}
	st, _ := image.Objects()
	if _, ok := st.File(sha([]byte(genuine))); ok {
		t.Error("content was indexed under the digest of a different file")
	}
	publishChunked(t, f, "good", map[string]string{"lib.so": genuine}, nil)
	if _, err := Pull(f.host()+"/app:good", io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, ok := st.File(sha([]byte(genuine))); !ok {
		t.Error("a verified file was not indexed")
	}
}

func TestPlainHTTPOnlyForLoopback(t *testing.T) {
	setup(t)
	for host, want := range map[string]string{"localhost:5000": "http", "127.0.0.1:5000": "http", "localhost.evil.com": "https",
		"127.0.0.1.evil.com": "https", "ghcr.io": "https"} {
		if c := New(image.Ref{Registry: host, Repo: "x"}, false); c.scheme != want {
			t.Errorf("%s uses %s, want %s", host, c.scheme, want)
		}
	}
	c := New(image.Ref{Registry: "ghcr.io", Repo: "x"}, false)
	if err := c.authenticate(`Bearer realm="http://169.254.169.254/latest",service="x"`); err == nil || !strings.Contains(err.Error(), "https") {
		t.Errorf("plain HTTP token server accepted: %v", err)
	}
}

func TestCredentialsFileStaysPrivate(t *testing.T) {
	setup(t)
	for _, host := range []string{"a.example", "b.example"} {
		if _, err := SaveCredentials(host, "u", "p"); err != nil {
			t.Fatal(err)
		}
	}
	RemoveCredentials("a.example")
	info, err := os.Stat(authPath())
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("auth.json after logout: %v %v", info.Mode(), err)
	}
	if u, _ := Credentials("b.example"); u != "u" {
		t.Error("logout dropped another registry's credentials")
	}
}

func TestPullStopsAtTheImageLimits(t *testing.T) {
	setup(t)
	f := newFake(t, "")
	files := map[string]string{"a": noise(1, 40<<10), "b": noise(2, 40<<10), "c": noise(3, 40<<10)}
	publish(t, f, "app", "plain", files)
	publishChunked(t, f, "chunked", files, nil)
	t.Setenv("KAITEN_MAX_IMAGE_FILES", "2")
	for _, tag := range []string{"plain", "chunked"} {
		for _, lazy := range []bool{false, true} {
			if _, err := pull(f.host()+"/app:"+tag, io.Discard, lazy); err == nil || !strings.Contains(err.Error(), "more than 2 files") {
				t.Errorf("%s, lazy %v: %v", tag, lazy, err)
			}
		}
	}
	if left, _ := filepath.Glob(filepath.Join(os.Getenv("KAITEN_ROOT"), "objects", "*", ".tmp-*")); len(left) > 0 {
		t.Errorf("refused pulls left %d temporary files", len(left))
	}
	t.Setenv("KAITEN_MAX_IMAGE_FILES", "3")
	for _, tag := range []string{"plain", "chunked"} {
		if _, err := Pull(f.host()+"/app:"+tag, io.Discard); err != nil {
			t.Errorf("%s at the limit: %v", tag, err)
		}
	}
	t.Setenv("KAITEN_MAX_IMAGE_FILES", "2")
	if _, err := Pull(f.host()+"/app:plain", io.Discard); err != nil {
		t.Errorf("an image that is already stored: %v", err)
	}
}
