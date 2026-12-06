// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/image"
)

var uploadChunk int64 = 32 << 20

func (c *Client) uploadIfMissing(digest string, size int64, body io.ReaderAt, out io.Writer) error {
	short := image.ShortID(digest)
	if c.hasBlob(digest) {
		fmt.Fprintf(out, "%s: Layer already exists\n", short)
		return nil
	}
	req, _ := http.NewRequest("POST", c.url("blobs/uploads/"), nil)
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		return httpError(resp, "start upload")
	}
	loc, err := resp.Request.URL.Parse(resp.Header.Get("Location"))
	if err != nil {
		return err
	}

	fmt.Fprintf(out, "%s: Pushing (%s)\n", short, HumanSize(size))
	var final io.Reader = io.NewSectionReader(body, 0, size)
	finalSize := size
	if size > uploadChunk {
		if loc, err = c.uploadChunks(loc, body, size); err != nil {
			return fmt.Errorf("upload %s: %w", short, err)
		}
		final, finalSize = http.NoBody, 0
	}
	q := loc.Query()
	q.Set("digest", digest)
	loc.RawQuery = q.Encode()
	req, _ = http.NewRequest("PUT", loc.String(), final)
	req.ContentLength = finalSize
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err = c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		return httpError(resp, "upload "+short)
	}
	fmt.Fprintf(out, "%s: Pushed\n", short)
	return nil
}

func (c *Client) uploadChunks(loc *url.URL, body io.ReaderAt, size int64) (*url.URL, error) {
	for off := int64(0); off < size; {
		n := min(uploadChunk, size-off)
		var resp *http.Response
		var err error
		for attempt := 0; attempt < 3; attempt++ {
			section := func() io.ReadCloser { return io.NopCloser(io.NewSectionReader(body, off, n)) }
			req, _ := http.NewRequest("PATCH", loc.String(), section())
			req.GetBody = func() (io.ReadCloser, error) { return section(), nil }
			req.ContentLength = n
			req.Header.Set("Content-Type", "application/octet-stream")
			req.Header.Set("Content-Range", fmt.Sprintf("%d-%d", off, off+n-1))
			if resp, err = c.Do(req); err == nil && resp.StatusCode < 500 {
				break
			}
			if resp != nil {
				resp.Body.Close()
			}
		}
		if err != nil {
			return nil, err
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusAccepted {
			return nil, httpError(resp, fmt.Sprintf("chunk at %d", off))
		}
		next, err := resp.Request.URL.Parse(resp.Header.Get("Location"))
		if err != nil {
			return nil, err
		}
		loc, off = next, off+n
	}
	return loc, nil
}

func (c *Client) mountable(b image.Blob) (string, bool) {
	reg, repo, ok := strings.Cut(b.Source, "/")
	return repo, ok && reg == c.ref.Registry && repo != c.ref.Repo
}

func (c *Client) mount(digest, from string) bool {
	req, _ := http.NewRequest("POST", c.url("blobs/uploads/")+"?mount="+digest+"&from="+from, nil)
	resp, err := c.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusAccepted {
		if loc, err := resp.Request.URL.Parse(resp.Header.Get("Location")); err == nil {
			del, _ := http.NewRequest("DELETE", loc.String(), nil)
			if r, err := c.Do(del); err == nil {
				r.Body.Close()
			}
		}
	}
	return resp.StatusCode == http.StatusCreated
}

func (c *Client) hasBlob(digest string) bool {
	req, _ := http.NewRequest("HEAD", c.url("blobs/"+digest), nil)
	resp, err := c.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
