// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layer

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"golang.org/x/sys/unix"
)

func FromDir(root string, st *cas.Store) ([]Entry, error) { return fromDir(root, st, false) }

func FromUpper(root string, st *cas.Store) ([]Entry, error) { return fromDir(root, st, true) }

func fromDir(root string, st *cas.Store, overlay bool) ([]Entry, error) {
	var entries []Entry
	var files []int
	seen := map[uint64]string{}

	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		if rel == "." {
			rel = ""
		}

		info, err := d.Info()
		if err != nil {
			return err
		}
		sys := info.Sys().(*syscall.Stat_t)
		e := Entry{
			Path:  filepath.ToSlash(rel),
			Mode:  uint32(sys.Mode) & 0o7777,
			UID:   sys.Uid,
			GID:   sys.Gid,
			Mtime: info.ModTime().Unix(),
			Rdev:  sys.Rdev,
		}

		e.Xattrs = readXattrs(p)
		switch sys.Mode & syscall.S_IFMT {
		case syscall.S_IFDIR:
			e.Kind = Dir
			if overlay && e.Path != "" && string(e.Xattrs[overlayOpaque]) == "y" {
				entries = append(entries, Entry{Path: e.Path, Kind: Opaque})
			}
		case syscall.S_IFLNK:
			e.Kind = Symlink
			if e.Link, err = os.Readlink(p); err != nil {
				return err
			}
		case syscall.S_IFREG:
			if first, ok := seen[sys.Ino]; ok && sys.Nlink > 1 {
				e.Kind, e.Link = Hardlink, first
				break
			}
			seen[sys.Ino] = e.Path
			e.Kind = Reg
			files = append(files, len(entries))
		case syscall.S_IFCHR:
			e.Kind = Char
			if overlay && sys.Rdev == 0 {
				e = Entry{Path: e.Path, Kind: Whiteout}
			}
		case syscall.S_IFBLK:
			e.Kind = Block
		case syscall.S_IFIFO:
			e.Kind = Fifo
		default:
			return nil
		}

		for k := range e.Xattrs {
			if strings.HasPrefix(k, "user.overlay.") || strings.HasPrefix(k, "trusted.overlay.") {
				delete(e.Xattrs, k)
			}
		}
		if len(e.Xattrs) == 0 {
			e.Xattrs = nil
		}
		entries = append(entries, e)
		return nil
	})
	if err == nil {
		err = chunkFiles(root, entries, files, st)
	}
	if ferr := st.Flush(); err == nil {
		err = ferr
	}
	return entries, err
}

const overlayOpaque = "user.overlay.opaque"

func readXattrs(p string) map[string][]byte {
	buf := make([]byte, 4096)
	n, err := unix.Llistxattr(p, buf)
	if err != nil || n == 0 {
		return nil
	}
	out := map[string][]byte{}
	for _, name := range strings.Split(strings.TrimRight(string(buf[:n]), "\x00"), "\x00") {
		v := make([]byte, 4096)
		if m, err := unix.Lgetxattr(p, name, v); err == nil {
			out[name] = v[:m]
		}
	}
	return out
}

func chunkFiles(root string, entries []Entry, files []int, st *cas.Store) error {
	var next atomic.Int64
	var failed atomic.Pointer[error]
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), len(files)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for failed.Load() == nil {
				k := int(next.Add(1)) - 1
				if k >= len(files) {
					return
				}
				e := &entries[files[k]]
				f, err := os.Open(filepath.Join(root, filepath.FromSlash(e.Path)))
				if err == nil {
					e.Chunks, e.Size, err = storeChunks(f, st)
					f.Close()
				}
				if err != nil {
					failed.CompareAndSwap(nil, &err)
				}
			}
		}()
	}
	wg.Wait()
	if err := failed.Load(); err != nil {
		return *err
	}
	return nil
}
