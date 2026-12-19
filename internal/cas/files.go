// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cas

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/store"
)

func (s *Store) filePath(digest string) (string, bool) {
	h, ok := strings.CutPrefix(digest, "sha256:")
	if _, err := hex.DecodeString(h); !ok || err != nil || len(h) != 64 {
		return "", false
	}
	return filepath.Join(filepath.Clean(s.dir)+".files", h[:2], h), true
}

func (s *Store) RememberFile(digest string, refs []store.ChunkRef) error {
	p, ok := s.filePath(digest)
	if !ok {
		return nil
	}
	buf := make([]byte, 0, len(refs)*36)
	for _, r := range refs {
		buf = append(buf, r.Hash[:]...)
		buf = binary.LittleEndian.AppendUint32(buf, r.Length)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp" + hex.EncodeToString(buf[:min(len(buf), 4)])
	if err := os.WriteFile(tmp, buf, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func (s *Store) VerifyFile(digest string, refs []store.ChunkRef) bool {
	h := sha256.New()
	for _, r := range refs {
		data, err := s.Get(r.Hash, r.Length)
		if err != nil {
			return false
		}
		h.Write(data)
	}
	return digest == "sha256:"+hex.EncodeToString(h.Sum(nil))
}

func (s *Store) File(digest string) ([]store.ChunkRef, bool) {
	p, ok := s.filePath(digest)
	if !ok {
		return nil, false
	}
	buf, err := os.ReadFile(p)
	if err != nil || len(buf)%36 != 0 {
		return nil, false
	}
	refs := make([]store.ChunkRef, 0, len(buf)/36)
	for ; len(buf) > 0; buf = buf[36:] {
		var r store.ChunkRef
		copy(r.Hash[:], buf)
		r.Length = binary.LittleEndian.Uint32(buf[32:])
		if !s.Has(r.Hash) {
			return nil, false
		}
		refs = append(refs, r)
	}
	return refs, true
}
