// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"archive/tar"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tarOf(t *testing.T, entries ...tar.Header) string {
	t.Helper()
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	for _, h := range entries {
		body := h.Linkname
		if h.Typeflag == tar.TypeReg {
			h.Size, h.Linkname = int64(len(body)), ""
		}
		tw.WriteHeader(&h)
		if h.Typeflag == tar.TypeReg {
			tw.Write([]byte(body))
		}
	}
	tw.Close()
	return b.String()
}

func TestCpStoppedContainersAndTarStreams(t *testing.T) {
	setup(t)
	k(t, "", "run", "--name", "cpstop", "--network", "none", image, "sh", "-c", "mkdir -p /data/sub && echo kept > /data/sub/f && exit 4")
	defer k(t, "", "rm", "-f", "cpstop")

	host := t.TempDir()
	ok(t, "cp", "cpstop:/data", host)
	if b, _ := os.ReadFile(filepath.Join(host, "data", "sub", "f")); string(b) != "kept\n" {
		t.Fatalf("cp out of a stopped container: %q", b)
	}
	os.WriteFile(filepath.Join(host, "in"), []byte("put while stopped"), 0o644)
	ok(t, "cp", filepath.Join(host, "in"), "cpstop:/data/in")

	r := k(t, "", "cp", "cpstop:/data", "-")
	names := map[string]bool{}
	tr := tar.NewReader(strings.NewReader(r.out))
	for h, err := tr.Next(); err == nil; h, err = tr.Next() {
		names[h.Name] = true
		if h.Name == "data/in" {
			if b, _ := io.ReadAll(tr); string(b) != "put while stopped" {
				t.Errorf("tar content %q", b)
			}
		}
	}
	if !names["data/sub/f"] || !names["data/in"] {
		t.Errorf("tar stream entries %v (%s)", names, r.err)
	}

	stream := tarOf(t,
		tar.Header{Name: "new/", Typeflag: tar.TypeDir, Mode: 0o755},
		tar.Header{Name: "new/a", Typeflag: tar.TypeReg, Mode: 0o600, Linkname: "from tar"},
		tar.Header{Name: "../../../../escape-dotdot", Typeflag: tar.TypeReg, Mode: 0o644, Linkname: "x"},
		tar.Header{Name: "hostlink", Typeflag: tar.TypeSymlink, Linkname: host},
		tar.Header{Name: "hostlink/escape-symlink", Typeflag: tar.TypeReg, Mode: 0o644, Linkname: "x"},
	)
	if r := k(t, stream, "cp", "-", "cpstop:/data"); r.code != 0 {
		t.Fatalf("cp - : %s", r.err)
	}
	for _, p := range []string{filepath.Join(host, "escape-symlink"), filepath.Join(filepath.Dir(os.Getenv("KAITEN_ROOT")), "escape-dotdot")} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("tar entry escaped the container to %s", p)
		}
	}
	ok(t, "start", "cpstop")
	eventually(t, "cpstop to exit", func() bool { return inspectState(t, "cpstop").State.Status == "exited" })
	k(t, "", "run", "-d", "--name", "cprun", "--network", "none", image, "sleep", "600")
	defer k(t, "", "rm", "-f", "cprun")
	ok(t, "cp", "cpstop:/data/new", host)
	if b, _ := os.ReadFile(filepath.Join(host, "new", "a")); string(b) != "from tar" {
		t.Errorf("tar extraction: %q", b)
	}
	if r := k(t, stream, "cp", "-", "cprun:/tmp"); r.code != 0 {
		t.Fatalf("cp - into a running container: %s", r.err)
	}
	if out := k(t, "", "exec", "cprun", "sh", "-c", "cat /tmp/new/a; ls /escape-dotdot /tmp/escape-dotdot 2>/dev/null").out; out != "from tar/tmp/escape-dotdot\n" {
		t.Errorf("running extraction: %q", out)
	}
}

func TestExportFlattensTheRootfs(t *testing.T) {
	setup(t)
	ok(t, "run", "-d", "--name", "exp", "--network", "none", "-v", "expvol:/vol", image, "sh", "-c", "echo mine > /made; echo v > /vol/inside; sleep 600")
	defer k(t, "", "rm", "-f", "exp")
	defer k(t, "", "volume", "rm", "expvol")
	eventually(t, "the file to be written", func() bool { return k(t, "", "exec", "exp", "test", "-f", "/made").code == 0 })
	for _, state := range []string{"running", "stopped"} {
		if state == "stopped" {
			ok(t, "stop", "-t", "0", "exp")
		}
		archive := filepath.Join(t.TempDir(), "rootfs.tar")
		ok(t, "export", "-o", archive, "exp")
		f, _ := os.Open(archive)
		names := map[string]bool{}
		tr := tar.NewReader(f)
		for h, err := tr.Next(); err == nil; h, err = tr.Next() {
			names[h.Name] = true
		}
		f.Close()
		if !names["made"] || !names["bin/sh"] && !names["bin/busybox"] {
			t.Errorf("%s export misses files (%d entries)", state, len(names))
		}
		if names["vol/inside"] || names["proc/self/status"] || names["proc/1/status"] {
			t.Errorf("%s export crossed into a volume or /proc", state)
		}
	}
}
