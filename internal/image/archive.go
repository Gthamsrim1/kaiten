// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package image

import (
	"archive/tar"
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/layer"
)

type archiveManifest struct {
	Config   string
	RepoTags []string
	Layers   []string
}

func SaveArchive(w io.Writer, names []string) error {
	st, err := Objects()
	if err != nil {
		return err
	}
	tw := tar.NewWriter(w)
	var manifest []archiveManifest
	var index []ociDescriptor
	written := map[string]bool{}

	for _, name := range names {
		img, err := Get(name)
		if err != nil {
			return err
		}
		m := archiveManifest{RepoTags: TagsOf(img.ID)}
		if r, err := ParseRef(name); err == nil && !strings.HasPrefix(img.ID, "sha256:"+hexOf(name)) {
			m.RepoTags = []string{r.Name()}
		}

		var diffIDs []string
		var layers []ociDescriptor
		for _, d := range img.Layers {
			t, err := LayerTarball(d, st, false)
			if err != nil {
				return err
			}
			member := blobMember(t.DiffID)
			if !written[member] {
				err = writeMember(tw, member, t.Size, t.File)
			}
			t.Close()
			if err != nil {
				return err
			}
			written[member] = true
			RememberDiffID(t.DiffID, d)
			diffIDs = append(diffIDs, t.DiffID)
			m.Layers = append(m.Layers, member)
			layers = append(layers, ociDescriptor{MediaType: "application/vnd.oci.image.layer.v1.tar", Digest: t.DiffID, Size: t.Size})
		}

		cfgDesc, err := writeBlob(tw, OCIConfig(img, diffIDs))
		if err != nil {
			return err
		}
		m.Config = blobMember(cfgDesc.Digest)
		manifest = append(manifest, m)
		descs, err := writeOCIManifest(tw, cfgDesc, layers, m.RepoTags)
		if err != nil {
			return err
		}
		index = append(index, descs...)
	}

	if err := writeOCIIndex(tw, index); err != nil {
		return err
	}
	data, _ := json.Marshal(manifest)
	if err := writeMember(tw, "manifest.json", int64(len(data)), strings.NewReader(string(data))); err != nil {
		return err
	}
	return tw.Close()
}

func writeMember(tw *tar.Writer, name string, size int64, r io.Reader) error {
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: size, ModTime: time.Unix(0, 0), Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	_, err := io.Copy(tw, r)
	return err
}

func LoadArchive(f *os.File) ([]*Image, error) {
	unlock, err := home.RLock("store")
	if err != nil {
		return nil, err
	}
	defer unlock()

	budget, err := NewBudget()
	if err != nil {
		return nil, err
	}
	small := map[string][]byte{}
	held := 0

	if err := eachMember(f, func(name string, size int64, r io.Reader) error {
		if strings.HasSuffix(name, ".json") || size <= 1<<20 {
			data, err := io.ReadAll(io.LimitReader(r, 16<<20))
			if held += len(name) + len(data); held > 256<<20 {
				return errors.New("archive has more than 256 MB of small files")
			}
			small[name] = data
			return err
		}
		return nil
	}); err != nil {
		return nil, err
	}
	var manifest []archiveManifest
	if err := json.Unmarshal(small["manifest.json"], &manifest); err != nil {
		var ok bool
		if manifest, ok = manifestFromIndex(small); !ok {
			return nil, errors.New("not an image archive: no manifest.json or OCI index.json")
		}
	}

	type config struct {
		Architecture string
		Config       Config
		RootFS       struct {
			DiffIDs []string `json:"diff_ids"`
		} `json:"rootfs"`
		History []History `json:"history"`
	}
	configs := map[string]*config{}
	diffOf := map[string]string{}
	for _, m := range manifest {
		var cfg config
		if err := json.Unmarshal(small[m.Config], &cfg); err != nil {
			return nil, fmt.Errorf("config %s: %w", m.Config, err)
		}
		for _, d := range cfg.RootFS.DiffIDs {
			if err := CheckDigest(d); err != nil {
				return nil, fmt.Errorf("config %s: diff_ids: %w", m.Config, err)
			}
		}
		configs[m.Config] = &cfg
		for i, l := range m.Layers {
			if i < len(cfg.RootFS.DiffIDs) {
				diffOf[l] = cfg.RootFS.DiffIDs[i]
			}
		}
	}

	st, err := Objects()
	if err != nil {
		return nil, err
	}
	stored := map[string]string{}
	sizes := map[string]int64{}
	for member, diffID := range diffOf {
		if d, ok := LayerByDiffID(diffID); ok {
			entries, err := layer.Load(LayerPath(d))
			if err == nil {
				err = budget.AddEntries(entries)
			}
			if err != nil {
				return nil, err
			}
			stored[member], sizes[member] = d, layer.Size(entries)
		}
	}
	if err := eachMember(f, func(name string, _ int64, r io.Reader) error {
		if _, wanted := diffOf[name]; !wanted || stored[name] != "" {
			return nil
		}
		plain, err := layer.Decompress(bufio.NewReader(r))
		if err != nil {
			return err
		}
		h := sha256.New()
		content := io.TeeReader(plain, h)
		entries, err := layer.FromTar(content, st, budget)
		if err == nil {
			_, err = io.Copy(io.Discard, content)
		}
		if err != nil {
			return err
		}
		if got := sum(h); got != diffOf[name] {
			return fmt.Errorf("layer %s has diff ID %s, the image config says %s", name, got, diffOf[name])
		}
		d, err := SaveLayer(entries)
		stored[name], sizes[name] = d, layer.Size(entries)
		RememberDiffID(diffOf[name], d)
		return err
	}); err != nil {
		st.Discard()
		return nil, err
	}
	st.Sync()

	var out []*Image
	for _, m := range manifest {
		cfg := configs[m.Config]
		var digests []string
		var size int64
		for _, l := range m.Layers {
			d := stored[l]
			if d == "" {
				return nil, fmt.Errorf("layer %s missing from archive", l)
			}
			digests = append(digests, d)
			size += sizes[l]
		}
		img, err := FromLayers(digests, size, cfg.Architecture, cfg.Config)
		if err != nil {
			return nil, err
		}
		if len(img.History) == 0 && len(cfg.History) > 0 {
			img.History = cfg.History
			if err := Save(img); err != nil {
				return nil, err
			}
		}
		for _, t := range m.RepoTags {
			if err := Tag(t, img.ID); err != nil {
				return nil, err
			}
		}
		out = append(out, img)
	}
	return out, nil
}

func eachMember(f *os.File, fn func(name string, size int64, r io.Reader) error) error {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	tr := tar.NewReader(f)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag == tar.TypeReg {
			if err := fn(strings.TrimPrefix(hdr.Name, "./"), hdr.Size, tr); err != nil {
				return err
			}
		}
	}
}
