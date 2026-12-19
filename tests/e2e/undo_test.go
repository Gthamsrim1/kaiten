// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUndoRestoresAContainer(t *testing.T) {
	root := ownRoot(t)
	ok(t, "run", "-d", "--init", "--name", "web", "--network", "none", image, "sh", "-c", "[ -f /note ] || echo kept > /note; sleep 600")
	eventually(t, "the file", func() bool { return k(t, "", "exec", "web", "cat", "/note").code == 0 })
	ok(t, "rm", "-f", "web")
	if strings.Contains(ok(t, "ps", "-a"), "web") {
		t.Fatal("rm left the container")
	}
	if out := ok(t, "undo", "--list"); !strings.Contains(out, "container web") || !strings.Contains(out, "kaiten rm -f web") {
		t.Errorf("undo --list: %s", out)
	}
	if out := ok(t, "system", "df"); !strings.Contains(out, "kept 24 hours for kaiten undo") {
		t.Errorf("df does not show the removed container: %s", out)
	}

	ok(t, "create", "--name", "web", "--network", "none", image, "true")
	if r := k(t, "", "undo"); r.code != 1 || !strings.Contains(r.err, "new container named web") {
		t.Errorf("undo over an existing name: %d %s%s", r.code, r.out, r.err)
	}
	ok(t, "rename", "web", "other")
	if out := ok(t, "undo"); !strings.Contains(out, "restored container web") {
		t.Errorf("undo: %s", out)
	}
	ok(t, "start", "web")
	if out := ok(t, "exec", "web", "cat", "/note"); out != "kept\n" {
		t.Errorf("restored container lost its files: %q", out)
	}
	if left, _ := os.ReadDir(filepath.Join(root, "trash")); len(left) != 0 {
		t.Errorf("trash after undo: %v", left)
	}
	if out := ok(t, "undo"); !strings.Contains(out, "nothing to undo") {
		t.Errorf("second undo: %s", out)
	}
}

func TestUndoBringsBackAProjectDatabase(t *testing.T) {
	ownRoot(t)
	dir := t.TempDir()
	write := "[ -f /db/rows ] || echo precious > /db/rows"
	if multiUID() {
		write += "; chown -R 70:70 /db; chmod 700 /db"
	}
	os.WriteFile(filepath.Join(dir, "kaiten.yml"), []byte("name: undoproj\nservices:\n  db:\n    image: "+image+
		"\n    init: true\n    command: [sh, -c, '"+write+"; touch /ready; sleep 600']\n    volumes: [data:/db]\n"), 0o644)
	if r := inDir(t, dir, "up", "-d"); r.code != 0 {
		t.Fatalf("up: %s", r.err)
	}
	eventually(t, "the data", func() bool { return k(t, "", "exec", "undoproj-db", "test", "-e", "/ready").code == 0 })
	if r := inDir(t, dir, "down", "-v"); r.code != 0 {
		t.Fatalf("down: %s", r.err)
	}
	if strings.Contains(ok(t, "volume", "ls"), "undoproj_data") {
		t.Fatal("down -v left the volume")
	}
	out := ok(t, "undo")
	if !strings.Contains(out, "restored volume undoproj_data") || !strings.Contains(out, "restored container undoproj-db") {
		t.Fatalf("undo: %s", out)
	}
	if r := inDir(t, dir, "up", "-d"); r.code != 0 {
		t.Fatalf("up after undo: %s", r.err)
	}
	if out := ok(t, "exec", "undoproj-db", "cat", "/db/rows"); out != "precious\n" {
		t.Errorf("restored volume: %q", out)
	}
	inDir(t, dir, "down")
}

func TestUndoLimits(t *testing.T) {
	root := ownRoot(t)
	ok(t, "volume", "create", "v")
	os.WriteFile(filepath.Join(root, "volumes", "v", "_data", "f"), []byte("old"), 0o644)
	ok(t, "volume", "rm", "v")
	ok(t, "volume", "create", "v")
	if r := k(t, "", "undo", "v"); r.code != 1 || !strings.Contains(r.err, "new volume named v") {
		t.Errorf("undo over an existing volume: %d %s", r.code, r.err)
	}
	if r := k(t, "", "undo", "nosuch"); r.code != 1 {
		t.Errorf("undo of an unknown name exited %d", r.code)
	}
	for stdin, code := range map[string]int{"": 1, "n\n": 1} {
		if r := k(t, stdin, "undo", "--empty"); r.code != code {
			t.Errorf("undo --empty with input %q exited %d", stdin, r.code)
		}
	}
	batches, _ := filepath.Glob(filepath.Join(root, "trash", "*", "batch.json"))
	if len(batches) != 1 {
		t.Fatalf("batches: %v", batches)
	}

	var b map[string]any
	data, _ := os.ReadFile(batches[0])
	json.Unmarshal(data, &b)
	b["At"] = time.Now().Add(-23 * time.Hour)
	data, _ = json.Marshal(b)
	os.WriteFile(batches[0], data, 0o644)
	ok(t, "ps")
	if !exists(batches[0]) {
		t.Error("a 23 hour old batch was deleted")
	}
	b["At"] = time.Now().Add(-25 * time.Hour)
	data, _ = json.Marshal(b)
	os.WriteFile(batches[0], data, 0o644)
	ok(t, "ps")
	if exists(batches[0]) {
		t.Error("a 25 hour old batch was kept")
	}

	ok(t, "volume", "rm", "v")
	ok(t, "undo", "--empty", "-f")
	if out := ok(t, "undo"); !strings.Contains(out, "nothing to undo") {
		t.Errorf("after --empty: %s", out)
	}
}

func TestUndoNeedsTheImage(t *testing.T) {
	ownRoot(t)
	ok(t, "create", "--name", "c", "--network", "none", image, "true")
	if out := ok(t, "system", "prune", "--dry-run"); !strings.Contains(out, "after 24 hours") || strings.Contains(out, "image goes too") {
		t.Errorf("prune that keeps the image: %s", out)
	}
	if out := ok(t, "system", "prune", "-a", "--dry-run"); !strings.Contains(out, "image goes too") || strings.Contains(out, "after 24 hours") {
		t.Errorf("prune that removes the image: %s", out)
	}
	ok(t, "rm", "c")
	ok(t, "rmi", image)
	if r := k(t, "", "undo"); r.code != 1 || !strings.Contains(r.err, "exact image") {
		t.Errorf("undo without the image: %d %s%s", r.code, r.out, r.err)
	}
	ok(t, "import", rootfs(t), image)
	ok(t, "create", "--name", "d", "--network", "none", image, "true")
	ok(t, "system", "prune", "-a", "-f")
	if out := ok(t, "undo", "--list"); strings.Contains(out, "container d") {
		t.Errorf("a container pruned with its image was kept: %s", out)
	}
}

func TestUndoKeepsNothingOnAFullDisk(t *testing.T) {
	script := `mount -t tmpfs -o size=20m tmpfs "$1" || exit 77
export KAITEN_ROOT="$1/root"
"$2" volume create early && "$2" volume rm early && "$2" undo --list
echo FULL
dd if=/dev/zero of="$1/fill" bs=1k count=19700 2>/dev/null
"$2" volume create late && "$2" volume rm late && "$2" undo --list`
	out, err := exec.Command("unshare", "-Urm", "sh", "-c", script, "sh", t.TempDir(), bin).CombinedOutput()
	if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 77 || len(out) == 0 {
		t.Skip("cannot mount a small tmpfs here")
	}
	before, after, _ := strings.Cut(string(out), "FULL")
	if !strings.Contains(before, "volume early") {
		t.Errorf("with free space the volume was not kept: %s", out)
	}
	if !strings.Contains(after, "nothing to undo") {
		t.Errorf("on a full disk the trash was kept: %s", out)
	}
}
