// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	parts        []layer.TOCEntry
}

func isChunked(d Descriptor) bool {
	return d.Annotations[annTOCPosition] != "" && d.Annotations[annSplitPosition] != ""
}

func (c *Client) fetchChunked(d Descriptor, diffID string, st *cas.Store, row *progress.Layer) (int64, error) {
	var toc layer.TOC
	raw, err := c.annotatedPart(d, annTOCPosition, annTOCChecksum, 256<<20)
	if err != nil {
		return 0, fmt.Errorf("table of contents: %w", err)
	}
	if err := json.Unmarshal(raw, &toc); err != nil {
		return 0, fmt.Errorf("table of contents: %w", err)
	}
	split, err := c.annotatedPart(d, annSplitPosition, annSplitChecksum, 256<<20)
	if err != nil {
		return 0, fmt.Errorf("tar-split: %w", err)
	}

	known := map[string][]store.ChunkRef{}
	var missing []chunkedFile
	for _, f := range chunkedFiles(toc.Entries) {
		if refs, ok := st.File(f.digest); ok {
			known[f.name] = refs
		} else {
			missing = append(missing, f)
		}
	}
	fetched, err := c.fetchFiles(d, missing, st, row)
	if err != nil {
		return 0, err
	}
	for name, refs := range fetched {
		known[name] = refs
	}
	if err := st.Flush(); err != nil {
		return 0, err
	}
	if err := replayTarSplit(split, known, st, diffID); err != nil {
		return 0, err
	}
	entries, err := layer.FromTOC(toc.Entries, known)
	if err != nil {
		return 0, err
	}
	row.Done()
	return layer.Size(entries), layer.Save(image.LayerPath(d.Digest), entries)
}

func chunkedFiles(entries []layer.TOCEntry) []chunkedFile {
	var out []chunkedFile
	for _, e := range entries {
		switch {
		case e.Type == "reg" && e.Size > 0:
			out = append(out, chunkedFile{name: layer.Clean(e.Name), digest: e.Digest, size: e.Size, parts: []layer.TOCEntry{e}})
		case e.Type == "chunk" && len(out) > 0 && out[len(out)-1].name == layer.Clean(e.Name):
			out[len(out)-1].parts = append(out[len(out)-1].parts, e)
		}
	}
	return out
}

func (c *Client) annotatedPart(d Descriptor, posKey, sumKey string, limit int64) ([]byte, error) {
	pos := strings.Split(d.Annotations[posKey], ":")
	if len(pos) < 3 {
		return nil, errors.New("bad position annotation")
	}
	off, err1 := strconv.ParseInt(pos[0], 10, 64)
	n, err2 := strconv.ParseInt(pos[1], 10, 64)
	plain, err3 := strconv.ParseInt(pos[2], 10, 64)
	if err := errors.Join(err1, err2, err3); err != nil || off < 0 || n <= 0 || n > limit || plain > limit {
		return nil, errors.New("bad position annotation")
	}
	body, err := c.blobRange(d.Digest, off, off+n)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, n+1))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	if int64(len(data)) != n || "sha256:"+hex.EncodeToString(sum[:]) != d.Annotations[sumKey] {
		return nil, errors.New("checksum mismatch")
	}
	dec, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(uint64(limit)))
	if err != nil {
		return nil, err
	}
	defer dec.Close()
	out, err := dec.DecodeAll(data, make([]byte, 0, plain))
	if err == nil && int64(len(out)) != plain {
		err = errors.New("length mismatch")
	}
	return out, err
}

func (c *Client) blobRange(digest string, start, end int64) (io.ReadCloser, error) {
	req, _ := http.NewRequest("GET", c.url("blobs/"+digest), nil)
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

func (c *Client) fetchFiles(d Descriptor, files []chunkedFile, st *cas.Store, row *progress.Layer) (map[string][]store.ChunkRef, error) {
	sort.Slice(files, func(i, j int) bool { return files[i].parts[0].Offset < files[j].parts[0].Offset })
	var spans [][]chunkedFile
	var start, end int64
	for _, f := range files {
		fs, fe := f.parts[0].Offset, f.parts[len(f.parts)-1].EndOffset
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
			refs, n, err := c.fetchSpan(d, span, st)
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
