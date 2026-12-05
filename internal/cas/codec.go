// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cas

import (
	"errors"
	"runtime"
	"sync"

	"github.com/klauspost/compress/zstd"
)

const (
	encRaw  byte = 0
	encZstd byte = 1
)

var (
	encoder = sync.OnceValue(func() *zstd.Encoder {
		e, _ := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedDefault), zstd.WithEncoderConcurrency(min(runtime.GOMAXPROCS(0), 8)), zstd.WithLowerEncoderMem(true))
		return e
	})
	decoders = sync.Pool{New: func() any {
		d, _ := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true))
		return d
	}}
)

func encode(data []byte) []byte {
	out := encoder().EncodeAll(data, []byte{encZstd})
	if len(out) < len(data)+1 {
		return out
	}
	return append([]byte{encRaw}, data...)
}

func decode(obj []byte) ([]byte, error) { return decodeInto(obj, nil) }

func decodeInto(obj, dst []byte) ([]byte, error) {
	if len(obj) == 0 {
		return nil, errors.New("empty object")
	}
	switch obj[0] {
	case encRaw:
		return append(dst[:0], obj[1:]...), nil
	case encZstd:
		d := decoders.Get().(*zstd.Decoder)
		defer decoders.Put(d)
		return d.DecodeAll(obj[1:], dst[:0])
	}
	return nil, errors.New("unknown object encoding")
}

func Compress(data []byte) []byte { return encode(data) }

func Decompress(data []byte) ([]byte, error) { return decode(data) }
