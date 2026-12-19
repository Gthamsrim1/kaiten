// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	goruntime "runtime"
	"sync"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/progress"
	"github.com/Gthamsrim1/kaiten/internal/store"
)

type chunkIndex struct {
	toc              layer.TOC
	split            []byte
	files            []chunkedFile
	known            map[string][]store.ChunkRef
	knownSize, total int64
	indexSize        int64
	entries, meta    int64
}

func (cl *chunkIndex) charge(b *layer.Budget) error {
	var total int64
	for _, e := range cl.toc.Entries {
		size := e.Size
		if e.Type != "reg" {
			size = 0
		}
		meta := int64(len(e.Name) + len(e.LinkName))
		for k, v := range e.Xattrs {
			meta += int64(len(k) + len(v))
		}
		if err := b.Add(1, size, meta); err != nil {
			return err
		}
		cl.entries, total, cl.meta = cl.entries+1, total+size, cl.meta+meta
	}
	cl.total = total
	return nil
}

func (c *Client) chunkedIndex(d Descriptor, st *cas.Store) (*chunkIndex, error) {
	cl := &chunkIndex{known: map[string][]store.ChunkRef{}}
	raw, n, err := c.annotatedPart(d, annTOCPosition, d.Annotations[annTOCChecksum], 256<<20)
	cl.indexSize += n
	if err == nil {
		err = json.Unmarshal(raw, &cl.toc)
	}
	if err != nil {
		return nil, fmt.Errorf("table of contents: %w", err)
	}
	splitSum := d.Annotations[annSplitChecksum]
	if splitSum == "" {
		splitSum = cl.toc.TarSplitDigest
	}
	if cl.split, n, err = c.annotatedPart(d, annSplitPosition, splitSum, 256<<20); err != nil {
		return nil, fmt.Errorf("tar-split: %w", err)
	}
	cl.indexSize += n
	if cl.files, err = chunkedFiles(cl.toc.Entries); err != nil {
		return nil, err
	}
	for _, f := range cl.files {
		cl.total += f.size
		if refs, ok := st.File(f.digest); ok {
			cl.known[f.name] = refs
			cl.knownSize += f.size
		}
	}
	return cl, nil
}

func (cl *chunkIndex) worthRanges() bool { return cl.knownSize*4 >= cl.total }

func (cl *chunkIndex) remember(entries []layer.Entry, st *cas.Store) {
	files := make(map[string]chunkedFile, len(cl.files))
	for _, f := range cl.files {
		if f.size >= rememberMin {
			files[f.name] = f
		}
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, goruntime.GOMAXPROCS(0))
	for _, e := range entries {
		if f, ok := files[e.Path]; ok && len(e.Chunks) > 0 && e.Size == f.size {
			sem <- struct{}{}
			wg.Go(func() {
				defer func() { <-sem }()
				if st.VerifyFile(f.digest, e.Chunks) {
					st.RememberFile(f.digest, e.Chunks)
				}
			})
		}
	}
	wg.Wait()
}

const rememberMin = 16 << 10

func EnsureLazy(name, policy string, out io.Writer) (*image.Image, error) {
	if img, ok, err := local(name, policy); ok || err != nil {
		return img, err
	}
	return pull(name, out, true)
}

func EnsureLazyWith(name, policy string, rep Reporter) (*image.Image, error) {
	if img, ok, err := local(name, policy); ok || err != nil {
		return img, err
	}
	img, _, _, err := pullWith(name, rep, func(c *Client) { c.lazy = true })
	return img, err
}

func PullLazyWith(name string, rep Reporter) (*image.Image, error) {
	img, _, _, err := pullWith(name, rep, func(c *Client) { c.lazy = true })
	return img, err
}

func (c *Client) savePartial(d Descriptor, diffID string, cl *chunkIndex, row *progress.Layer) (int64, error) {
	source := c.ref.Registry + "/" + c.ref.Repo
	entries, err := layer.FromTOCRemote(cl.toc.Entries, source+"@"+d.Digest, cl.known)
	if err != nil {
		return 0, err
	}
	for _, e := range entries {
		if e.IsRemote() && !e.Remote.Verifiable() {
			return 0, errors.New("table of contents has no chunk digests")
		}
	}
	p := image.Pending{Source: source, DiffID: diffID, Size: d.Size, MediaType: d.MediaType, Split: cl.split}
	if err := image.SavePartial(d.Digest, entries, p); err != nil {
		return 0, err
	}
	row.Lazy(cl.indexSize)
	return layer.Size(entries), nil
}

func BlobRanges(ctx context.Context, blobRef string) (func(start, end int64) (io.ReadCloser, error), error) {
	repo, digest, ok := cutDigest(blobRef)
	if !ok {
		return nil, errors.New("bad blob reference " + blobRef)
	}
	ref, err := image.ParseRef(repo)
	if err != nil {
		return nil, err
	}
	cs := clients(ref)
	return func(start, end int64) (io.ReadCloser, error) {
		var err error
		for _, c := range cs {
			var body io.ReadCloser
			if body, err = c.blobRangeContext(ctx, digest, start, end); err == nil {
				return body, nil
			}
		}
		return nil, err
	}, nil
}

func cutDigest(s string) (string, string, bool) {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == '@' {
			return s[:i], s[i+1:], true
		}
	}
	return "", "", false
}
