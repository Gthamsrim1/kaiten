// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"encoding/base64"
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
	dockerCfg := filepath.Join(os.Getenv("HOME"), ".docker", "config.json")
	for _, p := range []string{authPath(), dockerCfg} {
		var f authFile
		if home.ReadJSON(p, &f) != nil {
			continue
		}
		for key, a := range f.Auths {
			if authKey(key) != registry {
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
	}
	return "", ""
}

func SaveCredentials(registry, user, pass string) error {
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
	if err := home.WriteJSON(authPath(), f); err != nil {
		return err
	}
	return os.Chmod(authPath(), 0o600)
}

func RemoveCredentials(registry string) error {
	var f authFile
	if err := home.ReadJSON(authPath(), &f); err != nil {
		return err
	}
	delete(f.Auths, registry)
	return home.WriteJSON(authPath(), f)
}

func authPath() string { return home.Path("auth.json") }

func authKey(k string) string {
	k = strings.TrimPrefix(strings.TrimPrefix(k, "https://"), "http://")
	k, _, _ = strings.Cut(k, "/")
	if k == "index.docker.io" || k == image.DockerHubHost {
		return image.DockerHub
	}
	return k
}
