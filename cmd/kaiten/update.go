// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
)

const releases = "https://github.com/Gthamsrim1/kaiten/releases"

func cmdSelfUpdate(args []string) {
	cmd := newCommand("self-update", "[--version vX.Y.Z]")
	want := cmd.string("version", "", "install this release instead of the newest")
	cmd.parse(args)

	self, err := os.Executable()
	if err == nil {
		self, err = filepath.EvalSymlinks(self)
	}
	if err != nil {
		fatal(err)
	}
	if strings.HasPrefix(self, "/usr/bin/") || strings.HasPrefix(self, "/bin/") {
		fatalf("%s belongs to a package manager; update kaiten with it (apt, dnf, pacman, brew, ...)", self)
	}
	tag := *want
	if tag == "" {
		if tag, err = latestTag(); err != nil {
			fatal(err)
		}
	}
	if strings.TrimPrefix(tag, "v") == version {
		fmt.Println(good("●"), "kaiten", version, "is up to date")
		return
	}

	asset := "kaiten-linux-" + goruntime.GOARCH
	bin, err := download(releases + "/download/" + tag + "/" + asset)
	if err != nil {
		fatal(err)
	}
	sums, err := download(releases + "/download/" + tag + "/SHA256SUMS")
	if err != nil {
		fatal(err)
	}
	sum := sha256.Sum256(bin)
	if !hasSum(sums, asset, hex.EncodeToString(sum[:])) {
		fatalf("%s from %s does not match SHA256SUMS; not installing it", asset, tag)
	}

	tmp, err := os.CreateTemp(filepath.Dir(self), ".kaiten-update-")
	if err != nil {
		fatalf("cannot write to %s (%v); run it with sudo or reinstall", filepath.Dir(self), err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(bin); err == nil {
		err = tmp.Sync()
	}
	tmp.Close()
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		fatal(err)
	}
	if err := os.Rename(tmp.Name(), self); err != nil {
		fatal(err)
	}
	fmt.Println(good("●"), "kaiten", version, "→", strings.TrimPrefix(tag, "v"), dimmed("("+self+")"))
}

func latestTag() (string, error) {
	data, err := download("https://api.github.com/repos/Gthamsrim1/kaiten/releases?per_page=1")
	if err != nil {
		return "", err
	}
	var list []struct {
		Tag string `json:"tag_name"`
	}
	if err := json.Unmarshal(data, &list); err != nil || len(list) == 0 {
		return "", fmt.Errorf("no releases found at %s", releases)
	}
	return list[0].Tag, nil
}

func download(url string) ([]byte, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "kaiten/"+version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

func hasSum(list []byte, name, sum string) bool {
	s := bufio.NewScanner(bytes.NewReader(list))
	for s.Scan() {
		f := strings.Fields(s.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && f[0] == sum {
			return true
		}
	}
	return false
}
