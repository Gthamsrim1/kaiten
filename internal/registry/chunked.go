// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/progress"
	"github.com/Gthamsrim1/kaiten/internal/store"
	"github.com/klauspost/compress/zstd"
)

const (
	annTOCPosition   = "io.github.containers.zstd-chunked.manifest-position"
	annTOCChecksum   = "io.github.containers.zstd-chunked.manifest-checksum"
	annSplitPosition = "io.github.containers.zstd-chunked.tarsplit-position"
	annSplitChecksum = "io.github.containers.zstd-chunked.tarsplit-checksum"
	maxSpan          = 64 << 20
)

type chunkedFile struct {
	name, digest string
	size         int64
	parts        []layer.Part
	start, end   int64
}

func isChunked(d Descriptor) bool {
	return d.Annotations[annTOCPosition] != "" && d.Annotations[annSplitPosition] != ""
}

func (c *Client) fetchChunked(d Descriptor, diffID string, cl *chunkIndex, st *cas.Store, budget *layer.Budget, row *progress.Layer) (int64, error) {
	var missing []chunkedFile
	for _, f := range cl.files {
		if _, ok := cl.known[f.name]; !ok {
			missing = append(missing, f)
		}
	}
	fetched, err := c.fetchFiles(d, missing, st, budget, row)
	if err != nil {
		return 0, err
	}
	known := maps.Clone(cl.known)
	maps.Copy(known, fetched)
	if err := st.Flush(); err != nil {
		return 0, err
	}
	if err := replayTarSplit(cl.split, known, st, diffID); err != nil {
		return 0, err
	}
	entries, err := layer.FromTOC(cl.toc.Entries, known)
	if err != nil {
		return 0, err
	}
	row.Done()
	return layer.Size(entries), layer.Save(image.LayerPath(d.Digest), entries)
}

func chunkedFiles(entries []layer.TOCEntry) ([]chunkedFile, error) {
	parts, err := layer.FileParts(entries)
	if err != nil {
		return nil, err
	}
	var out []chunkedFile
	for _, e := range entries {
		if e.Type != "reg" || e.Size == 0 {
			continue
		}
		if err := image.CheckDigest(e.Digest); err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name, err)
		}
		f := chunkedFile{name: layer.Clean(e.Name), digest: e.Digest, size: e.Size, parts: parts[layer.Clean(e.Name)]}
		f.start, f.end = layer.Extent(f.parts)
		out = append(out, f)
	}
	return out, nil
}

func (c *Client) annotatedPart(d Descriptor, posKey, want string, limit int64) ([]byte, int64, error) {
	pos := strings.Split(d.Annotations[posKey], ":")
	if len(pos) < 3 {
		return nil, 0, errors.New("bad position annotation")
	}
	off, err1 := strconv.ParseInt(pos[0], 10, 64)
	n, err2 := strconv.ParseInt(pos[1], 10, 64)
	plain, err3 := strconv.ParseInt(pos[2], 10, 64)
	if err := errors.Join(err1, err2, err3); err != nil || off < 0 || n <= 0 || n > limit || plain > limit {
		return nil, 0, errors.New("bad position annotation")
	}
	body, err := c.blobRange(d.Digest, off, off+n)
	if err != nil {
		return nil, 0, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, n+1))
	if err != nil {
		return nil, 0, err
	}
	sum := sha256.Sum256(data)
	if int64(len(data)) != n || want == "" || "sha256:"+hex.EncodeToString(sum[:]) != want {
		return nil, 0, errors.New("checksum mismatch")
	}
	dec, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(uint64(limit)))
	if err != nil {
		return nil, 0, err
	}
	defer dec.Close()
	out, err := dec.DecodeAll(data, make([]byte, 0, plain))
	if err == nil && int64(len(out)) != plain {
		err = errors.New("length mismatch")
	}
	return out, n, err
}

func (c *Client) blobRange(digest string, start, end int64) (io.ReadCloser, error) {
	return c.blobRangeContext(context.Background(), digest, start, end)
}

func (c *Client) blobRangeContext(ctx context.Context, digest string, start, end int64) (io.ReadCloser, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", c.url("blobs/"+digest), nil)
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end-1))
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusPartialContent {
		resp.Body.Close()
		return nil, fmt.Errorf("registry answered a range request with %s", resp.Status)
	}
	return resp.Body, nil
}

func (c *Client) fetchFiles(d Descriptor, files []chunkedFile, st *cas.Store, budget *layer.Budget, row *progress.Layer) (map[string][]store.ChunkRef, error) {
	sort.Slice(files, func(i, j int) bool { return files[i].start < files[j].start })
	var spans [][]chunkedFile
	var start, end int64
	for _, f := range files {
		fs, fe := f.start, f.end
		if n := len(spans); n > 0 && fs >= end && fs-end < 256<<10 && fe-start <= maxSpan {
			spans[n-1], end = append(spans[n-1], f), fe
			continue
		}
		spans, start, end = append(spans, []chunkedFile{f}), fs, fe
	}
	var (
		mu    sync.Mutex
		out   = map[string][]store.ChunkRef{}
		errs  []error
		wg    sync.WaitGroup
		sem   = make(chan struct{}, 4)
		total int64
	)
	for _, span := range spans {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			refs, n, err := c.fetchSpan(d, span, st, budget)
			mu.Lock()
			defer mu.Unlock()
			total += n
			row.Downloading(total, d.Size)
			if err != nil {
				errs = append(errs, err)
			}
			for k, v := range refs {
				out[k] = v
			}
		})
	}
	wg.Wait()
	return out, errors.Join(errs...)
}
