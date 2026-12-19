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
	"github.com/Gthamsrim1/kaiten/internal/events"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/platform"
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
	History []image.History `json:"history"`
}

type Reporter interface {
	Message(string)
	Layer(id string, size int64) *progress.Layer
}

func Ensure(name, policy string, out io.Writer) (*image.Image, error) {
	if img, ok, err := local(name, policy); ok || err != nil {
		return img, err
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

func EnsurePlatform(name, policy string, p platform.Platform, rep Reporter) (*image.Image, error) {
	if policy != "always" {
		img, err := image.GetPlatform(name, p)
		if err == nil || !errors.Is(err, image.ErrNotFound) || policy == "never" {
			return img, err
		}
	}
	img, _, _, err := pullWith(name, rep, func(c *Client) { c.platform = &p })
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
	for _, cand := range candidates(name) {
		if img, cerr := image.Get(cand); cerr == nil {
			return img, true, nil
		}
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

func Pull(name string, out io.Writer) (*image.Image, error) { return pull(name, out, false) }

func pull(name string, out io.Writer, lazy bool) (*image.Image, error) {
	ref, err := image.ParseRef(name)
	if err != nil {
		return nil, err
	}
	before := cas.Counters()
	start := time.Now()
	v := progress.NewPullView(out, "pull "+ref.Name())
	img, digest, fresh, err := pullWith(name, v, func(c *Client) { c.lazy = lazy })
	if err != nil {
		v.Done(false, "could not pull "+ref.Name()+": "+err.Error())
		v.Stop()
		return nil, err
	}
	if !fresh {
		v.Done(true, ref.Name()+" is already up to date", "   digest "+shortDigest(digest))
		v.Stop()
		return img, nil
	}
	st := cas.Counters().Since(before)
	fetched := v.Fetched()
	layers := "layers"
	if len(img.Layers) == 1 {
		layers = "layer"
	}
	summary := fmt.Sprintf("%s · %d %s · %s fetched · %s new on disk", ref.Name(), len(img.Layers), layers, progress.Human(fetched), progress.Human(st.Written))
	extra := []string{}
	if st.Reused > 0 {
		extra = append(extra, fmt.Sprintf("   %s was already stored and reused (%d chunks)", progress.Human(st.ReusedBytes), st.Reused))
	}
	extra = append(extra, "   digest "+shortDigest(digest)+" · "+progress.Seconds(time.Since(start)))
	v.Done(true, summary, extra...)
	v.Stop()
	return img, nil
}

func shortDigest(d string) string {
	if len(d) > 19 {
		return d[:19] + "…"
	}
	return d
}

func PullWith(name string, rep Reporter) (img *image.Image, digest string, fresh bool, err error) {
	return pullWith(name, rep, func(*Client) {})
}

func pullWith(name string, rep Reporter, set func(*Client)) (img *image.Image, digest string, fresh bool, err error) {
	unlock, err := home.RLock("store")
	if err != nil {
		return nil, "", false, err
	}
	defer unlock()
	if _, err := readSources(); err != nil {
		return nil, "", false, err
	}
	for _, cand := range candidates(name) {
		ref, perr := image.ParseRef(cand)
		if perr != nil {
			return nil, "", false, perr
		}
		for _, c := range clients(ref) {
			set(c)
			if img, digest, fresh, err = c.pull(ref, rep); err == nil {
				return img, digest, fresh, nil
			}
		}
	}
	return nil, "", false, err
}

func (c *Client) pull(ref image.Ref, rep Reporter) (*image.Image, string, bool, error) {
	m, digest, err := c.Resolve()
	if err != nil {
		return nil, "", false, err
	}
	if key := requiredKey(ref); key != "" {
		if err := c.verify(key, c.top, digest); err != nil {
			return nil, "", false, err
		}
	}

	fresh := false
	img, err := image.Get(m.Config.Digest)
	if err == nil && !c.lazy {
		err = image.Complete(img)
	}
	if err != nil {
		if img, err = c.fetchImage(m, rep); err != nil {
			return nil, "", false, err
		}
		fresh = true
	}
	if c.platform != nil && img.Architecture != c.platform.Arch {
		return nil, "", false, fmt.Errorf("%s has no image for %s (it is for linux/%s)", ref.Name(), c.platform, img.Architecture)
	}
	img.RepoDigests = appendUnique(img.RepoDigests, ref.Repository()+"@"+digest)
	if err := image.Save(img); err != nil {
		return nil, "", false, err
	}
	if c.platform != nil {
		if err := image.RememberPlatform(ref.Name(), *c.platform, img.ID); err != nil {
			return nil, "", false, err
		}
	} else if ref.Tag != "" {
		if err := image.Tag(ref.Name(), img.ID); err != nil {
			return nil, "", false, err
		}
	}
	events.Record("image", "pull", img.ID, events.Named(ref.Name()))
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
	for _, d := range cfg.RootFS.DiffIDs {
		if err := image.CheckDigest(d); err != nil {
			return nil, fmt.Errorf("image config: diff_ids: %w", err)
		}
	}

	st, err := image.Objects()
	if err != nil {
		return nil, err
	}

	budget, err := image.NewBudget()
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
		diffID := ""
		if i < len(cfg.RootFS.DiffIDs) {
			diffID = cfg.RootFS.DiffIDs[i]
		}
		wg.Add(1)
		go func(d Descriptor, row *progress.Layer) {
			defer wg.Done()
			if !image.HasLayer(d.Digest) {
				row.Waiting()
			}
			sem <- struct{}{}
			defer func() { <-sem }()

			n, err := c.fetchLayer(d, diffID, st, budget, row)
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
		st.Discard()
		return nil, errs[0]
	}
	if err := st.Sync(); err != nil {
		return nil, err
	}

	img := &image.Image{
		ID: m.Config.Digest, Created: cfg.Created, Architecture: cfg.Architecture,
		OS: cfg.OS, Config: cfg.Config, Size: size, History: cfg.History,
	}
	for i, d := range m.Layers {
		img.Layers = append(img.Layers, d.Digest)
		if i < len(cfg.RootFS.DiffIDs) {
			image.RememberPulled(d.Digest, cfg.RootFS.DiffIDs[i], d.Size, c.ref.Registry+"/"+c.ref.Repo, d.MediaType)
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

func (c *Client) fetchLayer(d Descriptor, diffID string, st *cas.Store, budget *layer.Budget, row *progress.Layer) (int64, error) {
	if c.lazy && image.IsPartial(d.Digest) {
		return existing(image.PartialPath(d.Digest), budget, row)
	}
	if image.HasLayer(d.Digest) {
		return existing(image.LayerPath(d.Digest), budget, row)
	}
	var cl *chunkIndex
	if isChunked(d) && diffID != "" {
		if cl, _ = c.chunkedIndex(d, st); cl != nil {
			if err := cl.charge(budget); err != nil {
				return 0, err
			}
		}
		if cl != nil && c.lazy {
			if n, err := c.savePartial(d, diffID, cl, row); err == nil {
				return n, nil
			}
		}
		if cl != nil && cl.worthRanges() {
			if n, err := c.fetchChunked(d, diffID, cl, st, budget, row); err == nil {
				return n, nil
			}
		}
	}

	if cl != nil {
		budget.Refund(cl.entries, cl.total, cl.meta)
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
	defer r.Close()
	ahead := layer.ReadAhead(r)
	entries, err := layer.FromTar(ahead, st, budget)
	ahead.Close()
	if err != nil {
		return 0, err
	}
	r.Close()
	if _, err := io.Copy(io.Discard, tee); err != nil {
		return 0, err
	}
	if got := "sha256:" + hex.EncodeToString(h.Sum(nil)); got != d.Digest {
		return 0, fmt.Errorf("digest mismatch: got %s", got)
	}

	if cl != nil {
		cl.remember(entries, st)
	}
	row.Done()
	return layer.Size(entries), layer.Save(image.LayerPath(d.Digest), entries)
}

func existing(path string, budget *layer.Budget, row *progress.Layer) (int64, error) {
	entries, err := layer.Load(path)
	row.Exists()
	if err == nil {
		err = budget.AddEntries(entries)
	}
	return layer.Size(entries), err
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
