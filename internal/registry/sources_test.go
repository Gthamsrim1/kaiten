// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/image"
)

func writeSources(t *testing.T, json string) {
	t.Helper()
	config := filepath.Join(os.Getenv("HOME"), ".config")
	t.Setenv("XDG_CONFIG_HOME", config)
	dir := filepath.Join(config, "kaiten")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "registries.json"), []byte(json), 0o644)
}

func TestPullResumesAnInterruptedLayer(t *testing.T) {
	setup(t)
	f := newFake(t, "")
	files := map[string]string{}
	for i := range 200 {
		files[fmt.Sprintf("f%03d", i)] = strings.Repeat(fmt.Sprintf("%d-", i*7919), 400)
	}
	publish(t, f, "big", "1", files)
	f.cutAfter = 2000
	if _, err := Pull(f.host()+"/big:1", io.Discard); err != nil {
		t.Fatalf("pull after a dropped connection: %v", err)
	}
	if f.ranges != 1 {
		t.Errorf("resumed with %d range requests, want 1", f.ranges)
	}
}

func TestPullUsesMirrorFirst(t *testing.T) {
	setup(t)
	upstream, mirror := newFake(t, ""), newFake(t, "")
	publish(t, mirror, "app", "1", map[string]string{"from": "mirror"})
	publish(t, upstream, "other", "1", map[string]string{"from": "upstream"})
	writeSources(t, `{"mirrors":{"`+upstream.host()+`":["http://`+mirror.host()+`"]}}`)
	if _, err := Pull(upstream.host()+"/app:1", io.Discard); err != nil {
		t.Fatalf("pull through mirror: %v", err)
	}
	if mirror.layerGets() == 0 || upstream.layerGets() != 0 {
		t.Errorf("mirror served %d layers, upstream %d", mirror.layerGets(), upstream.layerGets())
	}
	if _, err := Pull(upstream.host()+"/other:1", io.Discard); err != nil {
		t.Errorf("fallback to upstream when the mirror lacks the image: %v", err)
	}
}

func TestShortNameSearch(t *testing.T) {
	setup(t)
	empty, f := newFake(t, ""), newFake(t, "")
	publish(t, f, "team/tool", "2", map[string]string{"a": "b"})
	writeSources(t, `{"search":["`+empty.host()+`","`+f.host()+`"]}`)
	img, err := Ensure("team/tool:2", "missing", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := image.Get(f.host() + "/team/tool:2"); err != nil || got.ID != img.ID {
		t.Errorf("short name tagged as %v", err)
	}
	gets := f.layerGets()
	if again, err := Ensure("team/tool:2", "missing", io.Discard); err != nil || again.ID != img.ID || f.layerGets() != gets {
		t.Errorf("short name not found locally the second time: %v", err)
	}
	if c := candidates("quay.io/x/y"); len(c) != 1 || c[0] != "quay.io/x/y" {
		t.Errorf("qualified name expanded: %v", c)
	}
}

func TestCompatiblePlatforms(t *testing.T) {
	list := func(ps ...string) []Descriptor {
		var out []Descriptor
		for i, p := range ps {
			parts := strings.Split(p, "/")
			pl := &Platform{OS: parts[0], Architecture: parts[1]}
			if len(parts) > 2 {
				pl.Variant = parts[2]
			}
			out = append(out, Descriptor{Digest: fmt.Sprint(i), Platform: pl})
		}
		return out
	}
	for _, c := range []struct {
		arch, variant string
		offered       []string
		want          string
	}{
		{"amd64", "", []string{"linux/386", "linux/arm64/v8"}, "0"},
		{"amd64", "", []string{"linux/386", "linux/amd64"}, "1"},
		{"arm64", "v8", []string{"linux/arm/v6", "linux/arm/v7"}, "1"},
		{"arm64", "v8", []string{"linux/arm/v7", "linux/arm64"}, "1"},
		{"amd64", "", []string{"windows/amd64", "linux/s390x"}, ""},
	} {
		d, ok := pickPlatform(list(c.offered...), compatiblePlatforms(c.arch, c.variant))
		if got := map[bool]string{true: d.Digest}[ok]; got != c.want {
			t.Errorf("%s on %v picked %q, want %q", c.arch, c.offered, got, c.want)
		}
	}
}
