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

	"github.com/Gthamsrim1/kaiten/internal/pgp"
)

const releases = "https://github.com/Gthamsrim1/kaiten/releases"

var maxDownload = 256 << 20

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
	if *want == "" && older(tag, version) {
		fatalf("the newest release %s is older than this kaiten %s; not installing it (pass --version %s to downgrade)", tag, version, tag)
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
	sig, err := download(releases + "/download/" + tag + "/SHA256SUMS.asc")
	if err != nil {
		fatalf("%s has no signature for SHA256SUMS (%v); not installing it", tag, err)
	}
	if err := verifyRelease(bin, sums, sig, asset); err != nil {
		fatalf("%s from %s: %v; not installing it", asset, tag, err)
	}

	if err := replaceBinary(self, bin, tag); err != nil {
		fatal(err)
	}
	fmt.Println(good("●"), "kaiten", version, "→", strings.TrimPrefix(tag, "v"), dimmed("("+self+")"))
}

func latestTag() (string, error) {
	data, err := download("https://api.github.com/repos/Gthamsrim1/kaiten/releases/latest")
	if err != nil {
		return "", err
	}
	var latest struct {
		Tag string `json:"tag_name"`
	}
	if err := json.Unmarshal(data, &latest); err != nil || latest.Tag == "" {
		return "", fmt.Errorf("no releases found at %s", releases)
	}
	return latest.Tag, nil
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
	data, err := io.ReadAll(io.LimitReader(resp.Body, int64(maxDownload)+1))
	if err == nil && len(data) > maxDownload {
		return nil, fmt.Errorf("%s: larger than %d MB", url, maxDownload>>20)
	}
	return data, err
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

func verifyRelease(bin, sums, sig []byte, asset string) error {
	if err := pgp.Verify(pgp.ReleaseKey, sums, sig); err != nil {
		return fmt.Errorf("SHA256SUMS is not signed by the kaiten release key: %w", err)
	}
	sum := sha256.Sum256(bin)
	if !hasSum(sums, asset, hex.EncodeToString(sum[:])) {
		return fmt.Errorf("the binary does not match SHA256SUMS")
	}
	return nil
}
