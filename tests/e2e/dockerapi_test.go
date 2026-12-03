// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package e2e

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type apiClient struct {
	t *testing.T
	c *http.Client
}

func (a apiClient) do(method, path string, body any) (int, []byte) {
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, "http://kaiten/v1.43"+path, r)
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.c.Do(req)
	if err != nil {
		a.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out
}

func demux(b []byte) (stdout, stderr string) {
	for len(b) >= 8 {
		n := int(binary.BigEndian.Uint32(b[4:8]))
		if b[0] == 2 {
			stderr += string(b[8 : 8+n])
		} else {
			stdout += string(b[8 : 8+n])
		}
		b = b[8+n:]
	}
	return
}

func startAPI(t *testing.T) (apiClient, string) {
	sock := filepath.Join(t.TempDir(), "api", "docker.sock")
	cmd := exec.Command(bin, "system", "service", "--socket", sock)
	cmd.Env = os.Environ()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	eventually(t, "the API socket", func() bool { _, err := os.Stat(sock); return err == nil })
	return apiClient{t, &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", sock)
	}}}}, sock
}

func TestDockerAPI(t *testing.T) {
	setup(t)
	api, sock := startAPI(t)
	if st, _ := os.Stat(sock); st.Mode().Perm() != 0o600 {
		t.Errorf("socket mode %v, want 0600", st.Mode().Perm())
	}
	if code, body := api.do("GET", "/_ping", nil); code != 200 || string(body) != "OK" {
		t.Fatalf("ping: %d %s", code, body)
	}
	if code, _ := api.do("POST", "/containers/create", map[string]any{"Image": "missing:1"}); code != 404 {
		t.Errorf("create from a missing image: %d, want 404", code)
	}

	code, body := api.do("POST", "/containers/create?name=apitest", map[string]any{"Image": image,
		"Cmd": []string{"sh", "-c", "echo out; echo err >&2; exit 5"}, "HostConfig": map[string]any{"NetworkMode": "none"}})
	if code != 201 {
		t.Fatalf("create: %d %s", code, body)
	}
	defer k(t, "", "rm", "-f", "apitest", "apiexec")
	if code, body := api.do("POST", "/containers/apitest/start", nil); code != 204 {
		t.Fatalf("start: %d %s", code, body)
	}
	if _, body := api.do("POST", "/containers/apitest/wait", nil); !strings.Contains(string(body), `"StatusCode":5`) {
		t.Errorf("wait: %s", body)
	}
	_, body = api.do("GET", "/containers/apitest/logs?stdout=1&stderr=1", nil)
	if out, errs := demux(body); out != "out\n" || errs != "err\n" {
		t.Errorf("logs: stdout %q stderr %q", out, errs)
	}
	if _, body := api.do("GET", "/containers/json?all=1", nil); !strings.Contains(string(body), `"/apitest"`) {
		t.Errorf("list: %s", body)
	}
	if code, _ := api.do("DELETE", "/containers/apitest", nil); code != 204 {
		t.Errorf("delete: %d", code)
	}

	_, body = api.do("POST", "/containers/create?name=apiexec", map[string]any{"Image": image, "Cmd": []string{"sleep", "600"},
		"HostConfig": map[string]any{"NetworkMode": "none", "AutoRemove": true}})
	var created struct{ Id string }
	json.Unmarshal(body, &created)
	api.do("POST", "/containers/apiexec/start", nil)
	_, body = api.do("POST", "/containers/apiexec/exec", map[string]any{"Cmd": []string{"sh", "-c", "echo hi; exit 3"}, "AttachStdout": true})
	var ex struct{ Id string }
	json.Unmarshal(body, &ex)
	_, body = api.do("POST", "/exec/"+ex.Id+"/start", map[string]any{})
	if out, _ := demux(body); out != "hi\n" {
		t.Errorf("exec output %q", out)
	}
	if _, body := api.do("GET", "/exec/"+ex.Id+"/json", nil); !strings.Contains(string(body), `"ExitCode":3`) {
		t.Errorf("exec inspect: %s", body)
	}
	api.do("POST", "/containers/apiexec/kill", nil)
	eventually(t, "auto-removal", func() bool { return k(t, "", "inspect", created.Id).code != 0 })
	if _, body := api.do("POST", "/containers/"+created.Id+"/wait?condition=removed", nil); !strings.Contains(string(body), `"StatusCode":137`) {
		t.Errorf("wait for an auto-removed container: %s", body)
	}
}
