// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package zstdchunked

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/klauspost/compress/zstd"
)

func trailer(out *counter, toc []layer.TOCEntry, split []byte) (map[string]string, error) {
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
	if err != nil {
		return nil, err
	}
	defer enc.Close()
	ts := enc.EncodeAll(split, nil)
	tocJSON, err := json.Marshal(layer.TOC{Version: 1, Entries: toc, TarSplitDigest: digestOf(ts)})
	if err != nil {
		return nil, err
	}
	tocZ := enc.EncodeAll(tocJSON, nil)
	tocOff, err := skippable(out, tocZ)
	if err != nil {
		return nil, err
	}
	tsOff, err := skippable(out, ts)
	if err != nil {
		return nil, err
	}
	footer := make([]byte, 64)
	for i, v := range []int64{tocOff, int64(len(tocZ)), int64(len(tocJSON)), 1, tsOff, int64(len(ts)), int64(len(split))} {
		binary.LittleEndian.PutUint64(footer[8*i:], uint64(v))
	}
	copy(footer[56:], footerMagic)
	if _, err := skippable(out, footer); err != nil {
		return nil, err
	}
	return map[string]string{
		TOCPosition:   fmt.Sprintf("%d:%d:%d:1", tocOff, len(tocZ), len(tocJSON)),
		TOCChecksum:   digestOf(tocZ),
		SplitPosition: fmt.Sprintf("%d:%d:%d", tsOff, len(ts), len(split)),
		SplitChecksum: digestOf(ts),
	}, nil
}

func skippable(out *counter, data []byte) (int64, error) {
	var hdr [8]byte
	binary.LittleEndian.PutUint32(hdr[:4], skippableMagic)
	binary.LittleEndian.PutUint32(hdr[4:], uint32(len(data)))
	if _, err := out.Write(hdr[:]); err != nil {
		return 0, err
	}
	off := out.n
	_, err := out.Write(data)
	return off, err
}

func digestOf(b []byte) string {
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}
