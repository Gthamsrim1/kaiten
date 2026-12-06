// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layer

import (
	"fmt"
	"sort"
)

type Remote struct {
	Blob   string
	Digest string
	Parts  []Part
}

type Part struct {
	Offset, End int64
	At, Size    int64
	Digest      string
	Zeros       bool
}

func (e *Entry) IsRemote() bool { return e.Remote != nil && len(e.Chunks) == 0 && e.Size > 0 }

func (r *Remote) PartAt(off int64) int {
	return sort.Search(len(r.Parts), func(i int) bool { return r.Parts[i].At+r.Parts[i].Size > off })
}

func (r *Remote) Verifiable() bool {
	for _, p := range r.Parts {
		if p.Digest == "" && !p.Zeros {
			return false
		}
	}
	return true
}

func FileParts(toc []TOCEntry) (map[string][]Part, error) {
	out := map[string][]Part{}
	for i := 0; i < len(toc); i++ {
		t := toc[i]
		if t.Type != "reg" || t.Size == 0 {
			continue
		}
		group := []TOCEntry{t}
		for i+1 < len(toc) && toc[i+1].Type == "chunk" && toc[i+1].Name == t.Name {
			i++
			group = append(group, toc[i])
		}
		parts, err := normalize(group)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", t.Name, err)
		}
		out[Clean(t.Name)] = parts
	}
	return out, nil
}

func normalize(group []TOCEntry) ([]Part, error) {
	file := group[0]
	parts := make([]Part, len(group))
	for i, t := range group {
		size, at := t.ChunkSize, t.ChunkOffset
		if i == 0 {
			at = 0
			if size == 0 {
				size = file.Size
			}
		}
		parts[i] = Part{Offset: t.Offset, At: at, Size: size, Digest: t.ChunkDigest, Zeros: t.ChunkType == "zeros"}
		if i > 0 && t.EndOffset > t.Offset {
			parts[i].End = t.EndOffset
		}
	}
	if len(parts) == 1 && parts[0].Digest == "" {
		parts[0].Digest = file.Digest
	}
	for i := range parts {
		switch {
		case parts[i].End != 0:
		case i+1 < len(parts):
			parts[i].End = parts[i+1].Offset
		default:
			parts[i].End = file.EndOffset
		}
	}
	var at, prev int64
	for _, p := range parts {
		if p.At != at || p.Size <= 0 {
			return nil, fmt.Errorf("chunk at %d does not continue the file at %d", p.At, at)
		}
		if p.End < p.Offset || (p.End == p.Offset && !p.Zeros) || p.Offset < prev {
			return nil, fmt.Errorf("chunk at %d has a bad compressed range %d-%d", p.At, p.Offset, p.End)
		}
		at += p.Size
		prev = p.End
	}
	if at != file.Size {
		return nil, fmt.Errorf("chunks cover %d of %d bytes", at, file.Size)
	}
	return parts, nil
}

func Extent(parts []Part) (start, end int64) {
	if len(parts) == 0 {
		return 0, 0
	}
	return parts[0].Offset, parts[len(parts)-1].End
}
