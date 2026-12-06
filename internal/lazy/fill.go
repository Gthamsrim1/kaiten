// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lazy

import (
	"context"
	"fmt"
	"io"
	"sync"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/registry"
)

func init() {
	image.FinishLayer = func(digest string) error { return FillLayer(context.Background(), digest, true, nil) }
}

func FillLayer(ctx context.Context, digest string, wait bool, onReader func(*Reader)) error {
	unlock, ok, err := lockFill(digest, wait)
	if err != nil || !ok {
		return err
	}
	defer unlock()
	if !image.IsPartial(digest) {
		return nil
	}
	entries, err := layer.Load(image.PartialPath(digest))
	if err != nil {
		return err
	}
	pending, err := image.LoadPending(digest)
	if err != nil {
		return err
	}
	st, err := image.Objects()
	if err != nil {
		return err
	}
	r := New(ctx, st, remoteEntries(entries))
	if r != nil {
		defer r.Close()
		if onReader != nil {
			onReader(r)
		}
		if err := r.fetchAll(ctx); err != nil {
			return err
		}
	}
	byPath := map[string]*layer.Entry{}
	for i := range entries {
		byPath[entries[i].Path] = &entries[i]
	}
	if err := registry.VerifyTarSplit(pending.Split, pending.DiffID, func(name string, w io.Writer) (int64, error) {
		return r.copyTo(st, byPath[name], w)
	}); err != nil {
		image.DropPartial(digest)
		return err
	}
	return ingest(ctx, digest, entries, pending, r, st)
}

func remoteEntries(entries []layer.Entry) []*layer.Entry {
	var out []*layer.Entry
	for i := range entries {
		if entries[i].IsRemote() {
			out = append(out, &entries[i])
		}
	}
	return out
}

func (r *Reader) fetchAll(ctx context.Context) error {
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs error
		work = make(chan *file)
	)
	for range 4 {
		wg.Go(func() {
			for f := range work {
				if err := r.fetchFile(f); err != nil {
					mu.Lock()
					errs = err
					mu.Unlock()
				}
			}
		})
	}
	for _, b := range r.blobs {
		for _, f := range b.files {
			if ctx.Err() != nil {
				break
			}
			work <- f
		}
	}
	close(work)
	wg.Wait()
	if errs == nil {
		errs = ctx.Err()
	}
	return errs
}

func (r *Reader) fetchFile(f *file) error {
	f.b.mu.Lock()
	err := f.openLocked(r.st)
	f.b.mu.Unlock()
	if err == nil && f.cas != nil {
		r.Done.Add(f.compressed())
	}
	for i := 0; err == nil && f.cas == nil && i < len(f.parts); i++ {
		err = r.ensure(f, i, prefetchWindow)
	}
	return err
}

func (r *Reader) copyTo(st *cas.Store, e *layer.Entry, w io.Writer) (int64, error) {
	if e == nil {
		return 0, fmt.Errorf("tar-split names a file the table of contents lacks")
	}
	if !e.IsRemote() {
		return newCasFile(e.Chunks).copyTo(st, w)
	}
	f := r.files[e.Remote.Digest]
	if f.cas != nil {
		return f.cas.copyTo(st, w)
	}
	return io.Copy(w, io.NewSectionReader(f.fd, 0, f.size))
}
