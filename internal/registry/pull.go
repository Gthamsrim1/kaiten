// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
)

type ociConfig struct {
	Architecture string       `json:"architecture"`
	OS           string       `json:"os"`
	Created      time.Time    `json:"created"`
	Config       image.Config `json:"config"`
	RootFS       struct {
		DiffIDs []string `json:"diff_ids"`
	} `json:"rootfs"`
}

func Ensure(name, policy string, out io.Writer) (*image.Image, error) {
	if policy != "always" {
		img, err := image.Get(name)
		if err == nil || !errors.Is(err, image.ErrNotFound) || policy == "never" {
			return img, err
		}
		fmt.Fprintf(out, "Unable to find image '%s' locally\n", name)
	}
	return Pull(name, out)
}

func Pull(name string, out io.Writer) (*image.Image, error) {
	ref, err := image.ParseRef(name)
	if err != nil {
		return nil, err
	}
	unlock, err := home.RLock("store")
	if err != nil {
		return nil, err
	}
	defer unlock()

	c := New(ref, false)
	m, digest, err := c.Resolve()
	if err != nil {
		return nil, err
	}

	img, err := image.Get(m.Config.Digest)
	if err != nil {
		if img, err = c.fetchImage(m, out); err != nil {
			return nil, err
		}
	}
	img.RepoDigests = appendUnique(img.RepoDigests, ref.Repository()+"@"+digest)
	if err := image.Save(img); err != nil {
		return nil, err
	}
	if ref.Tag != "" {
		if err := image.Tag(ref.Name(), img.ID); err != nil {
			return nil, err
		}
	}
	fmt.Fprintf(out, "Digest: %s\nStatus: downloaded %s\n", digest, ref)
	return img, nil
}

func (c *Client) fetchImage(m *Manifest, out io.Writer) (*image.Image, error) {
	cfgBlob, err := c.readBlob(m.Config)
	if err != nil {
		return nil, err
	}
	var cfg ociConfig
	if err := json.Unmarshal(cfgBlob, &cfg); err != nil {
		return nil, fmt.Errorf("image config: %w", err)
	}

	st, err := image.Objects()
	if err != nil {
		return nil, err
	}

	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
		sem  = make(chan struct{}, 3)
		size int64
	)
	for _, d := range m.Layers {
		wg.Add(1)
		go func(d Descriptor) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			n, err := c.fetchLayer(d, st, out)
			mu.Lock()
			defer mu.Unlock()
			size += n
			if err != nil {
				errs = append(errs, fmt.Errorf("layer %s: %w", image.ShortID(d.Digest), err))
			}
		}(d)
	}
	wg.Wait()
	if len(errs) > 0 {
		return nil, errs[0]
	}
	if err := st.Sync(); err != nil {
		return nil, err
	}

	img := &image.Image{
		ID: m.Config.Digest, Created: cfg.Created, Architecture: cfg.Architecture,
		OS: cfg.OS, Config: cfg.Config, Size: size,
	}
	for i, d := range m.Layers {
		img.Layers = append(img.Layers, d.Digest)
		if i < len(cfg.RootFS.DiffIDs) {
			image.RememberDiffID(cfg.RootFS.DiffIDs[i], d.Digest)
		}
	}
	return img, nil
}

func (c *Client) fetchLayer(d Descriptor, st *cas.Store, out io.Writer) (int64, error) {
	id := image.ShortID(d.Digest)
	if image.HasLayer(d.Digest) {
		entries, err := layer.Load(image.LayerPath(d.Digest))
		fmt.Fprintf(out, "%s: Already exists\n", id)
		return layer.Size(entries), err
	}

	fmt.Fprintf(out, "%s: Pulling fs layer (%s)\n", id, HumanSize(d.Size))
	body, err := c.Blob(d.Digest)
	if err != nil {
		return 0, err
	}
	defer body.Close()

	h := sha256.New()
	tee := io.TeeReader(body, h)
	r, err := layer.Decompress(bufio.NewReaderSize(tee, 1<<20))
	if err != nil {
		return 0, err
	}
	entries, err := layer.FromTar(r, st)
	if err != nil {
		return 0, err
	}
	if _, err := io.Copy(io.Discard, tee); err != nil {
		return 0, err
	}
	if got := "sha256:" + hex.EncodeToString(h.Sum(nil)); got != d.Digest {
		return 0, fmt.Errorf("digest mismatch: got %s", got)
	}

	fmt.Fprintf(out, "%s: Pull complete\n", id)
	return layer.Size(entries), layer.Save(image.LayerPath(d.Digest), entries)
}

func (c *Client) readBlob(d Descriptor) ([]byte, error) {
	body, err := c.Blob(d.Digest)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, 64<<20))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	if "sha256:"+hex.EncodeToString(sum[:]) != d.Digest {
		return nil, fmt.Errorf("blob %s: digest mismatch", image.ShortID(d.Digest))
	}
	return data, nil
}

func appendUnique(list []string, s string) []string {
	if slices.Contains(list, s) {
		return list
	}
	return append(list, s)
}

func HumanSize(n int64) string {
	const unit = 1000
	if n < unit {
		return fmt.Sprintf("%dB", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f%cB", float64(n)/float64(div), "kMGTPE"[exp])
}
