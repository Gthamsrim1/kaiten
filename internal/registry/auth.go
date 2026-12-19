// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
)

type authFile struct {
	Auths map[string]struct {
		Auth string `json:"auth"`
	} `json:"auths"`
}

func Credentials(registry string) (user, pass string) {
	var own authFile
	home.ReadJSON(authPath(), &own)
	if u, p := own.lookup(registry); u != "" {
		return u, p
	}
	cfg := readDockerConfig()
	if h := cfg.helperFor(registry); h != "" {
		if u, p := helperGet(h, registry); u != "" {
			return u, p
		}
	}
	return cfg.lookup(registry)
}

func (f authFile) lookup(registry string) (string, string) {
	for key, a := range f.Auths {
		if !serverKey(key) || authKey(key) != registry {
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(a.Auth)
		if err != nil {
			continue
		}
		if u, p, ok := strings.Cut(string(raw), ":"); ok {
			return u, p
		}
	}
	return "", ""
}

func SaveCredentials(registry, user, pass string) (string, error) {
	if h := readDockerConfig().helperFor(registry); h != "" {
		if err := helperStore(h, registry, user, pass); err != nil {
			return "", err
		}
		return "docker-credential-" + h, nil
	}
	var f authFile
	_ = home.ReadJSON(authPath(), &f)
	if f.Auths == nil {
		f.Auths = map[string]struct {
			Auth string `json:"auth"`
		}{}
	}
	entry := f.Auths[registry]
	entry.Auth = base64.StdEncoding.EncodeToString([]byte(user + ":" + pass))
	f.Auths[registry] = entry
	return authPath(), f.save()
}

func (f authFile) save() error {
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(authPath()), 0o700); err != nil {
		return err
	}
	return home.WriteFile(authPath(), data, 0o600)
}

func RemoveCredentials(registry string) error {
	if h := readDockerConfig().helperFor(registry); h != "" {
		helperErase(h, registry)
	}
	var f authFile
	if err := home.ReadJSON(authPath(), &f); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	delete(f.Auths, registry)
	return f.save()
}

func authPath() string { return home.Path("auth.json") }

func serverKey(k string) bool {
	k = strings.TrimPrefix(strings.TrimPrefix(k, "https://"), "http://")
	_, path, _ := strings.Cut(k, "/")
	switch strings.Trim(path, "/") {
	case "", "v1", "v2":
		return true
	}
	return false
}

func authKey(k string) string {
	k = strings.TrimPrefix(strings.TrimPrefix(k, "https://"), "http://")
	k, _, _ = strings.Cut(k, "/")
	if k == "index.docker.io" || k == image.DockerHubHost {
		return image.DockerHub
	}
	return k
}
