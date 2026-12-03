// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"archive/tar"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDockerfileMountsAndInstructions(t *testing.T) {
	setup(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "token"), []byte("s3cr3t-value"), 0o600)
	os.MkdirAll(filepath.Join(dir, "src"), 0o755)
	os.WriteFile(filepath.Join(dir, "src", "input"), []byte("from context"), 0o644)
	var tgz strings.Builder
	zw := gzip.NewWriter(&tgz)
	tw := tar.NewWriter(zw)
	tw.WriteHeader(&tar.Header{Name: "pkg/readme", Mode: 0o644, Size: 8, Typeflag: tar.TypeReg})
	tw.Write([]byte("unpacked"))
	tw.Close()
	zw.Close()
	os.WriteFile(filepath.Join(dir, "bundle.tar.gz"), []byte(tgz.String()), 0o644)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("downloaded")) }))
	defer srv.Close()

	os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(`FROM `+image+` AS base
SHELL ["/bin/sh", "-e", "-c"]
RUN --mount=type=secret,id=token,required cat /run/secrets/token | wc -c > /secret-length
RUN --mount=type=bind,source=src,target=/in cat /in/input > /bound
RUN --mount=type=bind,source=src,target=/in,rw echo scribble > /in/input
RUN --mount=type=secret,id=absent echo optional-secret-skipped > /optional
ADD bundle.tar.gz /opt/
ADD `+srv.URL+`/file.txt /fetched.txt
VOLUME /data
HEALTHCHECK --interval=3s CMD true
FROM base AS unused
RUN exit 1
FROM base AS final
CMD ["sh", "-c", "cat /secret-length /bound /optional /opt/pkg/readme /fetched.txt"]
`), 0o644)
	r := k(t, "", "build", "-t", "e2emounts:1", "--target", "final", "--secret", "id=token,src="+filepath.Join(dir, "token"), dir)
	if r.code != 0 {
		t.Fatalf("build: %s", r.err)
	}
	if out := ok(t, "run", "--rm", "--network", "none", "e2emounts:1"); out != "12\nfrom contextoptional-secret-skipped\nunpackeddownloaded" {
		t.Errorf("image ran %q", out)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "src", "input")); string(b) != "from context" {
		t.Errorf("an rw bind mount changed the build context: %q", b)
	}
	ok(t, "create", "--name", "mountscan", "e2emounts:1")
	defer k(t, "", "rm", "mountscan")
	archive := ok(t, "export", "mountscan")
	if strings.Contains(archive, "s3cr3t") || strings.Contains(archive, "run/secrets/token") || strings.Contains(archive, "in/input") {
		t.Error("a secret or a mount point leaked into the image")
	}
	if out := ok(t, "inspect", "-f", "{{json .Config.Volumes}} {{index .Config.Healthcheck.Test 0}}", "e2emounts:1"); out != `{"/data":{}} CMD-SHELL`+"\n" {
		t.Errorf("volume and healthcheck: %q", out)
	}
	if r := k(t, "", "build", "-t", "e2emounts:2", dir); r.code == 0 || !strings.Contains(r.err, "token") {
		t.Errorf("a required secret was not enforced: %d %s", r.code, r.err)
	}
	if r := k(t, "", "build", "--platform", "linux/s390x", "-t", "e2emounts:3", dir); r.code == 0 {
		t.Error("a foreign --platform was accepted")
	}
}
