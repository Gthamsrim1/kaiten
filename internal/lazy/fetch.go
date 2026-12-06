// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lazy

import (
	"bufio"
	"fmt"
	"io"
	"sync"

	"github.com/klauspost/compress/zstd"
)

var (
	decoderOnce sync.Once
	decoder     *zstd.Decoder
	bufs        = sync.Pool{New: func() any { return new([]byte) }}
)

func decode(src, dst []byte) ([]byte, error) {
	decoderOnce.Do(func() {
		decoder, _ = zstd.NewReader(nil, zstd.WithDecoderConcurrency(0), zstd.WithDecoderMaxMemory(1<<30))
	})
	return decoder.DecodeAll(src, dst[:0])
}

func getBuf(n int64) *[]byte { return getBufInto(bufs.Get().(*[]byte), n) }

func getBufInto(b *[]byte, n int64) *[]byte {
	if int64(cap(*b)) < n {
		*b = make([]byte, n)
	}
	*b = (*b)[:n]
	return b
}

func (r *Reader) ensure(f *file, i int, window int64) error {
	b := f.b
	b.mu.Lock()
	defer b.mu.Unlock()
	for {
		if f.state[i] != statePresent && r.ctx.Err() != nil {
			return r.ctx.Err()
		}
		switch f.state[i] {
		case statePresent:
			return nil
		case stateInflight:
			b.cond.Wait()
		case stateUnknown:
			f.state[i] = stateInflight
			b.mu.Unlock()
			ok := f.staged(i)
			b.mu.Lock()
			f.state[i] = stateMissing
			if ok {
				f.state[i] = statePresent
				r.Done.Add(f.parts[i].End - f.parts[i].Offset)
			}
			b.cond.Broadcast()
		default:
			items := b.claim(r.st, f.first+i, window)
			b.mu.Unlock()
			err := r.fetch(b, items)
			b.mu.Lock()
			if err != nil {
				return err
			}
		}
	}
}

func (r *Reader) fetch(b *blob, items []item) (err error) {
	done := 0
	defer func() {
		if err == nil {
			return
		}
		b.mu.Lock()
		for _, it := range items[done:] {
			it.f.state[it.i] = stateMissing
		}
		b.cond.Broadcast()
		b.mu.Unlock()
	}()
	ranges, err := b.fetcher(r.ctx)
	if err != nil {
		return err
	}
	start, end := items[0].part().Offset, items[len(items)-1].part().End
	body, err := ranges(start, end)
	if err != nil {
		return err
	}
	defer body.Close()
	br := bufio.NewReaderSize(body, 256<<10)
	raw, out := getBuf(0), getBuf(0)
	defer bufs.Put(raw)
	defer bufs.Put(out)
	pos := start
	for _, it := range items {
		p := it.part()
		if _, err := br.Discard(int(p.Offset - pos)); err != nil {
			return err
		}
		getBufInto(raw, p.End-p.Offset)
		if _, err := io.ReadFull(br, *raw); err != nil {
			return err
		}
		pos = p.End
		data, err := decode(*raw, *getBufInto(out, p.Size))
		if err != nil || int64(len(data)) != p.Size || !matches(data, p.Digest) {
			return fmt.Errorf("chunk at %d of %s does not match its digest", p.At, it.f.digest)
		}
		*out = data
		if _, err := it.f.fd.WriteAt(data, p.At); err != nil {
			return err
		}
		r.Done.Add(p.End - p.Offset)
		b.mu.Lock()
		it.f.state[it.i] = statePresent
		done++
		b.cond.Broadcast()
		b.mu.Unlock()
	}
	return nil
}
