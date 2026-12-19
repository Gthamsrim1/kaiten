// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"archive/tar"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommitSaveLoad(t *testing.T) {
	setup(t)
	ok(t, "run", "--name", "cm", "--network", "none", "-e", "MODE=committed", image, "sh", "-c",
		"echo hello > /greeting; rm /etc/hostname 2>/dev/null; rm -rf /tmp; mkdir /tmp")
	defer k(t, "", "rm", "-f", "cm")
	id := strings.TrimSpace(ok(t, "commit", "cm", "committed:v1"))
	if !strings.HasPrefix(id, "sha256:") {
		t.Fatalf("commit printed %q", id)
	}
	if out := ok(t, "run", "--rm", "--network", "none", "committed:v1", "sh", "-c", "cat /greeting; echo $MODE"); out != "hello\ncommitted\n" {
		t.Errorf("committed image: %q", out)
	}

	ok(t, "commit", "-c", `CMD ["cat", "/greeting"]`, "-c", "ENV EXTRA=1", "-m", "first cut", "--author", "tester", "cm", "committed:v2")
	if out := ok(t, "run", "--rm", "--network", "none", "committed:v2"); out != "hello\n" {
		t.Errorf("commit -c CMD: %q", out)
	}
	if out := ok(t, "inspect", "-f", "{{.Author}}|{{.Comment}}|{{json .Config.Env}}", "committed:v2"); !strings.HasPrefix(out, "tester|first cut|") || !strings.Contains(out, "EXTRA=1") {
		t.Errorf("commit metadata: %q", out)
	}
	if r := k(t, "", "commit", "-c", "RUN rm -rf /", "cm"); r.code == 0 {
		t.Error("commit accepted a RUN change")
	}
	ok(t, "rmi", "committed:v2")

	archive := filepath.Join(t.TempDir(), "img.tar")
	ok(t, "save", "-o", archive, "committed:v1")
	names := tarNames(t, archive)
	if !names["manifest.json"] {
		t.Errorf("archive lacks manifest.json: %v", names)
	}
	ok(t, "rmi", "committed:v1")
	if strings.Contains(ok(t, "images"), "committed") {
		t.Error("rmi left the image")
	}
	if out := ok(t, "load", "-i", archive); !strings.Contains(out, "● loaded committed:v1") {
		t.Errorf("load printed %q", out)
	}
	f, _ := os.Open(archive)
	defer f.Close()
	cmd := exec.Command(bin, "load")
	cmd.Stdin = f
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("load from stdin: %v %s", err, out)
	}
	if out := ok(t, "run", "--rm", "--network", "none", "committed:v1", "cat", "/greeting"); out != "hello\n" {
		t.Errorf("loaded image: %q", out)
	}
	ok(t, "rmi", "committed:v1")

	if r := k(t, "", "save", "no/such:img"); r.code == 0 {
		t.Error("saved a missing image")
	}
}

func tarNames(t *testing.T, path string) map[string]bool {
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	names := map[string]bool{}
	tr := tar.NewReader(f)
	for h, err := tr.Next(); err == nil; h, err = tr.Next() {
		names[h.Name] = true
	}
	return names
}

func TestImageCommands(t *testing.T) {
	setup(t)
	ok(t, "tag", image, "alias:one")
	ok(t, "tag", "alias:one", "registry.example:5000/team/alias:two")
	list := ok(t, "images")
	for _, want := range []string{"alias", "one", "registry.example:5000/team/alias", "two"} {
		if !strings.Contains(list, want) {
			t.Errorf("images misses %q:\n%s", want, list)
		}
	}
	if out := ok(t, "rmi", "alias:one"); !strings.Contains(out, "○ untagged alias:one") || strings.Contains(out, "removed image") {
		t.Errorf("rmi of one of several tags: %q", out)
	}
	ok(t, "rmi", "registry.example:5000/team/alias:two")
	if r := k(t, "", "rmi", "alias:one"); r.code == 0 {
		t.Error("removed a missing tag")
	}

	ok(t, "create", "--name", "holder", "--network", "none", image, "true")
	defer k(t, "", "rm", "-f", "holder")
	ok(t, "tag", image, "extra:tag")
	if out := ok(t, "rmi", "extra:tag"); !strings.Contains(out, "○ untagged extra:tag") {
		t.Errorf("untagging an in-use image: %q", out)
	}
	if r := k(t, "", "rmi", image); r.code == 0 || !strings.Contains(r.err, "used by container") {
		t.Errorf("removed an image a container uses: %q", r.err)
	}

	df := ok(t, "system", "df")
	if !strings.Contains(df, "images") || !strings.Contains(df, "on disk") {
		t.Errorf("system df:\n%s", df)
	}
	if out := ok(t, "info"); !strings.Contains(out, "rootless") {
		t.Errorf("info: %s", out)
	}
	if out := ok(t, "version"); !strings.HasPrefix(out, "kaiten ") {
		t.Errorf("version: %s", out)
	}
}

func TestImportTarball(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	tarPath := filepath.Join(dir, "rootfs.tar")
	src := rootfs(t)
	if out, err := exec.Command("tar", "-C", src, "-czf", tarPath, ".").CombinedOutput(); err != nil {
		t.Skip("tar unavailable:", string(out))
	}
	ok(t, "import", tarPath, "fromtar:1")
	defer k(t, "", "rmi", "fromtar:1")
	if out := ok(t, "run", "--rm", "--network", "none", "fromtar:1", "echo", "imported"); out != "imported\n" {
		t.Errorf("imported image: %q", out)
	}
}

func TestPrune(t *testing.T) {
	setup(t)
	ok(t, "run", "--name", "done", "--network", "none", image, "true")
	ok(t, "tag", image, "prunable:1")
	ok(t, "rmi", "prunable:1")
	out := ok(t, "system", "prune", "-f")
	if !strings.Contains(out, "○ removed container done") {
		t.Errorf("system prune: %s", out)
	}
	if strings.Contains(ok(t, "ps", "-a"), "done") {
		t.Error("prune left the stopped container")
	}
	if !strings.Contains(ok(t, "images"), "e2e") {
		t.Error("prune removed a tagged image")
	}
}
