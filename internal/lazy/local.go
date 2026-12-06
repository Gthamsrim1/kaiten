// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lazy

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"sort"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/store"
	"golang.org/x/sys/unix"
)

type casFile struct {
	refs []store.ChunkRef
	offs []int64
	size int64
}

func newCasFile(refs []store.ChunkRef) *casFile {
	c := &casFile{refs: refs, offs: make([]int64, len(refs))}
	for i, r := range refs {
		c.offs[i] = c.size
		c.size += int64(r.Length)
	}
	return c
}

func (c *casFile) readAt(st *cas.Store, dst []byte, off int64) (int, error) {
	i := sort.Search(len(c.offs), func(i int) bool { return c.offs[i] > off }) - 1
	filled := 0
	for ; i >= 0 && i < len(c.refs) && filled < len(dst); i++ {
		m, err := st.ReadAt(c.refs[i].Hash, c.refs[i].Length, off+int64(filled)-c.offs[i], dst[filled:])
		if err != nil {
			return filled, err
		}
		filled += m
	}
	return filled, nil
}

func (c *casFile) copyTo(st *cas.Store, w io.Writer) (int64, error) {
	var n int64
	for _, r := range c.refs {
		data, err := st.Get(r.Hash, r.Length)
		if err != nil {
			return n, err
		}
		w.Write(data)
		n += int64(len(data))
	}
	return n, nil
}

func (f *file) markHoles() {
	fd := int(f.fd.Fd())
	var data [][2]int64
	for off := int64(0); off < f.size; {
		start, err := unix.Seek(fd, off, unix.SEEK_DATA)
		if err != nil {
			break
		}
		end, err := unix.Seek(fd, start, unix.SEEK_HOLE)
		if err != nil {
			return
		}
		data, off = append(data, [2]int64{start, end}), end
	}
	j := 0
	for i, p := range f.parts {
		if f.state[i] != stateUnknown {
			continue
		}
		for j < len(data) && data[j][1] <= p.At {
			j++
		}
		if j == len(data) || data[j][0] >= p.At+p.Size {
			f.state[i] = stateMissing
		}
	}
}

func (f *file) staged(i int) bool {
	p := f.parts[i]
	buf := getBuf(p.Size)
	defer bufs.Put(buf)
	if _, err := f.fd.ReadAt(*buf, p.At); err != nil && err != io.EOF {
		return false
	}
	return matches(*buf, p.Digest)
}

func matches(data []byte, digest string) bool {
	sum := sha256.Sum256(data)
	return "sha256:"+hex.EncodeToString(sum[:]) == digest
}
