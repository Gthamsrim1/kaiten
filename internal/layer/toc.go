// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layer

import (
	"archive/tar"
	"encoding/base64"
	"fmt"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/store"
)

type TOCEntry struct {
	Type        string            `json:"type"`
	Name        string            `json:"name"`
	LinkName    string            `json:"linkName,omitempty"`
	Mode        int64             `json:"mode,omitempty"`
	Size        int64             `json:"size,omitempty"`
	UID         int               `json:"uid,omitempty"`
	GID         int               `json:"gid,omitempty"`
	ModTime     *time.Time        `json:"modtime,omitempty"`
	DevMajor    int64             `json:"devMajor,omitempty"`
	DevMinor    int64             `json:"devMinor,omitempty"`
	Xattrs      map[string]string `json:"xattrs,omitempty"`
	Digest      string            `json:"digest,omitempty"`
	Offset      int64             `json:"offset,omitempty"`
	EndOffset   int64             `json:"endOffset,omitempty"`
	ChunkSize   int64             `json:"chunkSize,omitempty"`
	ChunkOffset int64             `json:"chunkOffset,omitempty"`
	ChunkType   string            `json:"chunkType,omitempty"`
}

type TOC struct {
	Version int        `json:"version"`
	Entries []TOCEntry `json:"entries"`
}

var tocTypes = map[string]byte{"dir": tar.TypeDir, "reg": tar.TypeReg, "symlink": tar.TypeSymlink,
	"hardlink": tar.TypeLink, "char": tar.TypeChar, "block": tar.TypeBlock, "fifo": tar.TypeFifo}

func FromTOC(toc []TOCEntry, files map[string][]store.ChunkRef) ([]Entry, error) {
	var out []Entry
	for _, t := range toc {
		if t.Type == "chunk" {
			continue
		}
		flag, ok := tocTypes[t.Type]
		if !ok {
			return nil, fmt.Errorf("%s: unknown entry type %q", t.Name, t.Type)
		}
		hdr := &tar.Header{Typeflag: flag, Name: t.Name, Linkname: t.LinkName, Mode: t.Mode, Uid: t.UID, Gid: t.GID,
			Size: t.Size, Devmajor: t.DevMajor, Devminor: t.DevMinor}
		if t.ModTime != nil {
			hdr.ModTime = *t.ModTime
		}
		for k, v := range t.Xattrs {
			raw, err := base64.StdEncoding.DecodeString(v)
			if err != nil {
				return nil, fmt.Errorf("%s: xattr %s: %w", t.Name, k, err)
			}
			if hdr.PAXRecords == nil {
				hdr.PAXRecords = map[string]string{}
			}
			hdr.PAXRecords["SCHILY.xattr."+k] = string(raw)
		}
		e, ok := fromHeader(hdr)
		if !ok {
			continue
		}
		if e.Kind == Reg {
			e.Size = t.Size
			if t.Size > 0 {
				if e.Chunks, ok = files[e.Path]; !ok {
					return nil, fmt.Errorf("%s: content missing", t.Name)
				}
			}
		}
		out = append(out, e)
	}
	return out, nil
}
