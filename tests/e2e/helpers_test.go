// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var (
	bin   string
	image = "e2e:latest"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "kaiten-e2e")
	if err != nil {
		panic(err)
	}
	bin = filepath.Join(dir, "kaiten")
	build := exec.Command("go", "build", "-o", bin, "../../cmd/kaiten")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		panic(err)
	}
	os.Setenv("KAITEN_ROOT", filepath.Join(dir, "root"))
	code := m.Run()
	exec.Command(bin, "rm", "-f", "--", "x").Run()
	if ids, _ := exec.Command(bin, "ps", "-aq").Output(); len(ids) > 0 {
		exec.Command(bin, append([]string{"rm", "-f"}, strings.Fields(string(ids))...)...).Run()
	}
	exec.Command(bin, "volume", "prune", "-a", "-f").Run()
	exec.Command(bin, "undo", "--empty", "-f").Run()
	exec.Command(bin, "__ns", "rm", dir).Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type result struct {
	out, err string
	code     int
}

func k(t *testing.T, stdin string, args ...string) result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("kaiten %v timed out\n%s%s", args, out.String(), errb.String())
	}
	r := result{out: out.String(), err: errb.String()}
	if exit, ok := err.(*exec.ExitError); ok {
		r.code = exit.ExitCode()
	} else if err != nil {
		t.Fatalf("kaiten %v: %v", args, err)
	}
	return r
}

func ok(t *testing.T, args ...string) string {
	t.Helper()
	r := k(t, "", args...)
	if r.code != 0 {
		t.Fatalf("kaiten %v exited %d\nstdout: %s\nstderr: %s", args, r.code, r.out, r.err)
	}
	return r.out
}

func setup(t *testing.T) {
	t.Helper()
	if exec.Command("unshare", "-Ur", "true").Run() != nil {
		t.Skip("user namespaces are not available")
	}
	if _, err := exec.LookPath("nsenter"); err != nil {
		t.Skip("nsenter not available")
	}
	if r := k(t, "", "images", "-q"); strings.TrimSpace(r.out) != "" {
		return
	}
	src := rootfs(t)
	ok(t, "import", src, image)
}

func rootfs(t *testing.T) string {
	t.Helper()
	if repo, _ := filepath.Abs("../../rootfs"); exists(filepath.Join(repo, "bin/busybox")) {
		return repo
	}
	busybox, err := exec.LookPath("busybox")
	if err != nil {
		t.Skip("no rootfs/ and no host busybox to build a test image from")
	}
	dir := t.TempDir()
	for _, d := range []string{"bin", "etc", "tmp", "root"} {
		os.MkdirAll(filepath.Join(dir, d), 0o755)
	}
	copyFile(t, busybox, filepath.Join(dir, "bin/busybox"))
	libs, _ := exec.Command("ldd", busybox).Output()
	for _, f := range strings.Fields(string(libs)) {
		if strings.HasPrefix(f, "/") {
			os.MkdirAll(filepath.Join(dir, filepath.Dir(f)), 0o755)
			copyFile(t, f, filepath.Join(dir, f))
		}
	}
	applets, _ := exec.Command(busybox, "--list").Output()
	for _, a := range strings.Fields(string(applets)) {
		os.Symlink("busybox", filepath.Join(dir, "bin", a))
	}
	os.WriteFile(filepath.Join(dir, "etc/passwd"), []byte("root:x:0:0:root:/root:/bin/sh\nnobody:x:65534:65534::/:/bin/sh\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "etc/group"), []byte("root:x:0:\nnobody:x:65534:\n"), 0o644)
	return dir
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, data, 0o755); err != nil {
		t.Fatal(err)
	}
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func multiUID() bool { _, err := exec.LookPath("newuidmap"); return err == nil }
