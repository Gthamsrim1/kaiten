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
	"strings"
	"sync"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/progress"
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

type Reporter interface {
	Message(string)
	Layer(id string, size int64) *progress.Layer
}

func Ensure(name, policy string, out io.Writer) (*image.Image, error) {
	if img, ok, err := local(name, policy); ok || err != nil {
		return img, err
	}
	if policy != "always" {
		fmt.Fprintf(out, "Unable to find image '%s' locally\n", displayName(name))
	}
	return Pull(name, out)
}

func EnsureWith(name, policy string, rep Reporter) (*image.Image, error) {
	if img, ok, err := local(name, policy); ok || err != nil {
		return img, err
	}
	img, _, _, err := PullWith(name, rep)
	return img, err
}

func local(name, policy string) (*image.Image, bool, error) {
	if policy == "always" {
		return nil, false, nil
	}
	img, err := image.Get(name)
	if err == nil {
		return img, true, nil
	}
	if !errors.Is(err, image.ErrNotFound) || policy == "never" {
		return nil, false, err
	}
	return nil, false, nil
}

func displayName(name string) string {
	if r, err := image.ParseRef(name); err == nil {
		return r.Name()
	}
	return name
}

func Pull(name string, out io.Writer) (*image.Image, error) {
	ref, err := image.ParseRef(name)
	if err != nil {
		return nil, err
	}
	v := progress.NewPullView(out)
	if !strings.Contains(name[strings.LastIndex(name, "/")+1:], ":") && !strings.Contains(name, "@") {
		v.Message("Using default tag: latest")
	}
	img, digest, fresh, err := PullWith(name, v)
	v.Stop()
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(out, "Digest: %s\n", digest)
	if fresh {
		fmt.Fprintf(out, "Status: Downloaded newer image for %s\n", ref.Name())
	} else {
		fmt.Fprintf(out, "Status: Image is up to date for %s\n", ref.Name())
	}
	fmt.Fprintln(out, ref.Registry+"/"+ref.Repo+":"+ref.Reference())
	return img, nil
}

func PullWith(name string, rep Reporter) (*image.Image, string, bool, error) {
	ref, err := image.ParseRef(name)
	if err != nil {
		return nil, "", false, err
	}
	unlock, err := home.RLock("store")
	if err != nil {
		return nil, "", false, err
	}
	defer unlock()

	c := New(ref, false)
	m, digest, err := c.Resolve()
	if err != nil {
		return nil, "", false, err
	}
	rep.Message(ref.Reference() + ": Pulling from " + ref.Repo)

	fresh := false
	img, err := image.Get(m.Config.Digest)
	if err != nil {
		if img, err = c.fetchImage(m, rep); err != nil {
			return nil, "", false, err
		}
		fresh = true
	}
	img.RepoDigests = appendUnique(img.RepoDigests, ref.Repository()+"@"+digest)
	if err := image.Save(img); err != nil {
		return nil, "", false, err
	}
	if ref.Tag != "" {
		if err := image.Tag(ref.Name(), img.ID); err != nil {
			return nil, "", false, err
		}
	}
	return img, digest, fresh, nil
}

func (c *Client) fetchImage(m *Manifest, rep Reporter) (*image.Image, error) {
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

	rows := make([]*progress.Layer, len(m.Layers))
	for i, d := range m.Layers {
		rows[i] = rep.Layer(image.ShortID(d.Digest), d.Size)
	}
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
		sem  = make(chan struct{}, 3)
		size int64
	)
	for i, d := range m.Layers {
		wg.Add(1)
		go func(d Descriptor, row *progress.Layer) {
			defer wg.Done()
			if !image.HasLayer(d.Digest) {
				row.Waiting()
			}
			sem <- struct{}{}
			defer func() { <-sem }()

			n, err := c.fetchLayer(d, st, row)
			mu.Lock()
			defer mu.Unlock()
			size += n
			if err != nil {
				errs = append(errs, fmt.Errorf("layer %s: %w", image.ShortID(d.Digest), err))
			}
		}(d, rows[i])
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

type counter struct {
	r   io.Reader
	n   int64
	of  int64
	row *progress.Layer
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	c.row.Downloading(c.n, c.of)
	return n, err
}

func (c *Client) fetchLayer(d Descriptor, st *cas.Store, row *progress.Layer) (int64, error) {
	if image.HasLayer(d.Digest) {
		entries, err := layer.Load(image.LayerPath(d.Digest))
		row.Exists()
		return layer.Size(entries), err
	}

	body, err := c.Blob(d.Digest)
	if err != nil {
		return 0, err
	}
	defer body.Close()

	h := sha256.New()
	tee := io.TeeReader(&counter{r: body, of: d.Size, row: row}, h)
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

	row.Done()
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
