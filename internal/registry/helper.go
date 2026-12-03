// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
)

type dockerConfig struct {
	authFile
	CredsStore  string            `json:"credsStore"`
	CredHelpers map[string]string `json:"credHelpers"`
}

func readDockerConfig() dockerConfig {
	dir := os.Getenv("DOCKER_CONFIG")
	if dir == "" {
		dir = filepath.Join(os.Getenv("HOME"), ".docker")
	}
	var cfg dockerConfig
	home.ReadJSON(filepath.Join(dir, "config.json"), &cfg)
	return cfg
}

func (cfg dockerConfig) helperFor(registry string) string {
	for k, h := range cfg.CredHelpers {
		if authKey(k) == registry {
			return h
		}
	}
	return cfg.CredsStore
}

func helperServer(registry string) string {
	if registry == image.DockerHub {
		return "https://index.docker.io/v1/"
	}
	return registry
}

type helperCreds struct {
	ServerURL string
	Username  string
	Secret    string
}

func runHelper(helper, action string, input []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker-credential-"+helper, action)
	cmd.Stdin = bytes.NewReader(input)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(out.String() + " " + errb.String())
		return nil, fmt.Errorf("docker-credential-%s %s: %v %s", helper, action, err, msg)
	}
	return out.Bytes(), nil
}

func helperGet(helper, registry string) (user, secret string) {
	out, err := runHelper(helper, "get", []byte(helperServer(registry)))
	if err != nil {
		return "", ""
	}
	var c helperCreds
	if json.Unmarshal(out, &c) != nil {
		return "", ""
	}
	return c.Username, c.Secret
}

func helperStore(helper, registry, user, secret string) error {
	data, _ := json.Marshal(helperCreds{ServerURL: helperServer(registry), Username: user, Secret: secret})
	_, err := runHelper(helper, "store", data)
	return err
}

func helperErase(helper, registry string) error {
	_, err := runHelper(helper, "erase", []byte(helperServer(registry)))
	return err
}
