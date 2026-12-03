// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/fsutil"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/project"
)

func (b *Builder) runMounts(ctx string, s project.Step) (mounts []container.Mount, env []string, cleanup func(), err error) {
	var temps []string
	cleanup = func() {
		for _, t := range temps {
			os.RemoveAll(t)
		}
	}
	for _, m := range s.Mounts {
		switch m.Type {
		case "secret":
			src := b.Secrets[m.ID]
			if src == "" {
				if m.Required {
					return nil, nil, cleanup, fmt.Errorf("secret %q is required: pass --secret id=%s,src=FILE", m.ID, m.ID)
				}
				continue
			}
			mounts = append(mounts, container.Mount{Type: "bind", Source: src, Target: m.Target, ReadOnly: true})
		case "ssh":
			sock := b.SSH[m.ID]
			if sock == "" {
				if m.Required {
					return nil, nil, cleanup, fmt.Errorf("ssh agent %q is required: pass --ssh %s", m.ID, m.ID)
				}
				continue
			}
			mounts = append(mounts, container.Mount{Type: "bind", Source: sock, Target: m.Target})
			env = append(env, "SSH_AUTH_SOCK="+m.Target)
		case "tmpfs":
			mounts = append(mounts, container.Mount{Type: "tmpfs", Target: m.Target})
		case "bind":
			src, err := contextPath(ctx, m.Source)
			if err != nil {
				return nil, nil, cleanup, err
			}
			if m.Writable {
				os.MkdirAll(home.Path("tmp"), 0o755)
				tmp, err := os.MkdirTemp(home.Path("tmp"), "bind-")
				if err != nil {
					return nil, nil, cleanup, err
				}
				temps = append(temps, tmp)
				copy := filepath.Join(tmp, "src")
				if err := fsutil.CopyTree(src, copy); err != nil {
					return nil, nil, cleanup, err
				}
				src = copy
			}
			mounts = append(mounts, container.Mount{Type: "bind", Source: src, Target: m.Target, ReadOnly: !m.Writable})
		}
	}
	return mounts, env, cleanup, nil
}

func contextPath(ctx, rel string) (string, error) {
	if r := filepath.Clean(rel); r == ".." || strings.HasPrefix(r, "../") {
		return "", fmt.Errorf("%s: forbidden path outside the build context", rel)
	}
	p, err := fsutil.SecureJoin(ctx, rel)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("RUN --mount=type=bind: %w", err)
	}
	return p, nil
}

func mountsKey(ctx string, s project.Step) []string {
	var out []string
	for _, m := range s.Mounts {
		k := fmt.Sprintf("%s:%s:%s:%s:%v", m.Type, m.ID, m.Source, m.Target, m.Writable)
		if m.Type == "bind" {
			if src, err := contextPath(ctx, m.Source); err == nil {
				k += ":" + treeDigest(src)
			}
		}
		out = append(out, k)
	}
	return out
}

func treeDigest(root string) string {
	h := sha256.New()
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		info, _ := d.Info()
		if info == nil {
			return nil
		}
		fmt.Fprintf(h, "%s\x00%o\x00", rel, info.Mode())
		if d.Type()&fs.ModeSymlink != 0 {
			link, _ := os.Readlink(p)
			h.Write([]byte(link))
		} else if d.Type().IsRegular() {
			if f, err := os.Open(p); err == nil {
				io.Copy(h, f)
				f.Close()
			}
		}
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))
}

func dropMountPoints(upper string, mounts []container.Mount) {
	for _, m := range mounts {
		p := filepath.Join(upper, filepath.Clean("/"+m.Target))
		for p != upper && strings.HasPrefix(p, upper+"/") {
			info, err := os.Lstat(p)
			if err != nil {
				break
			}
			if info.Mode().IsRegular() && info.Size() == 0 || info.IsDir() {
				if os.Remove(p) != nil {
					break
				}
			} else {
				break
			}
			p = filepath.Dir(p)
		}
	}
}

func (b *Builder) checkRequired(s project.Step) error {
	for _, m := range s.Mounts {
		switch {
		case m.Type == "secret" && m.Required && b.Secrets[m.ID] == "":
			return fmt.Errorf("secret %q is required: pass --secret id=%s,src=FILE", m.ID, m.ID)
		case m.Type == "ssh" && m.Required && b.SSH[m.ID] == "":
			return fmt.Errorf("ssh agent %q is required: pass --ssh %s", m.ID, m.ID)
		}
	}
	return nil
}
