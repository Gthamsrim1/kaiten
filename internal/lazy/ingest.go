// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lazy

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/store"
	"golang.org/x/sys/unix"
)

func ingest(ctx context.Context, digest string, entries []layer.Entry, pending image.Pending, r *Reader, st *cas.Store) error {
	unlock, err := home.RLock("store")
	if err != nil {
		return err
	}
	defer unlock()
	stored := map[string][]store.ChunkRef{}
	for i := range entries {
		e := &entries[i]
		if !e.IsRemote() {
			continue
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		refs, ok := stored[e.Remote.Digest]
		if !ok {
			if refs, err = r.store(st, r.files[e.Remote.Digest]); err != nil {
				return fmt.Errorf("%s: %w", e.Path, err)
			}
			stored[e.Remote.Digest] = refs
		}
		e.Chunks, e.Remote = refs, nil
	}
	if err := st.Sync(); err != nil {
		return err
	}
	if !image.IsPartial(digest) {
		return nil
	}
	if err := image.CompleteLayer(digest, entries, pending); err != nil {
		return err
	}
	for d := range stored {
		os.Remove(image.StagingPath(d))
	}
	return nil
}

func (r *Reader) store(st *cas.Store, f *file) ([]store.ChunkRef, error) {
	if f.cas != nil {
		return f.cas.refs, nil
	}
	h := sha256.New()
	refs, n, err := layer.StoreChunks(io.TeeReader(bufio.NewReaderSize(io.NewSectionReader(f.fd, 0, f.size), 1<<20), h), st)
	if err == nil && n != f.size {
		err = fmt.Errorf("staged %d of %d bytes", n, f.size)
	}
	if err == nil && f.digest == "sha256:"+hex.EncodeToString(h.Sum(nil)) {
		st.RememberFile(f.digest, refs)
	}
	return refs, err
}

func lockFill(digest string, wait bool) (func(), bool, error) {
	if err := os.MkdirAll(home.Path("locks"), 0o755); err != nil {
		return nil, false, err
	}
	f, err := os.OpenFile(home.Path("locks", "fill-"+strings.TrimPrefix(digest, "sha256:")), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, false, err
	}
	how := unix.LOCK_EX
	if !wait {
		how |= unix.LOCK_NB
	}
	if err := unix.Flock(int(f.Fd()), how); err != nil {
		f.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return func() { f.Close() }, true, nil
}
