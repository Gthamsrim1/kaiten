// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package fsck

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/Gthamsrim1/kaiten/internal/cas"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
)

type Result struct {
	Chunks    int
	Total     int
	BadChunks int
	BadLayers []string
	BadImages []string
	BadTags   []string
}

func (r Result) OK() bool {
	return r.BadChunks == 0 && len(r.BadLayers)+len(r.BadImages)+len(r.BadTags) == 0
}

func Run(repair bool) (Result, error) { return Sample(repair, 1) }

func Sample(repair bool, fraction float64) (Result, error) {
	var res Result
	lock := home.Lock
	if !repair {
		lock = home.RLock
	}
	unlock, err := lock("store")
	if err != nil {
		return res, err
	}
	defer unlock()

	st, err := image.Objects()
	if err != nil {
		return res, err
	}
	bad, n, total := badChunks(st, fraction)
	res.Chunks, res.Total, res.BadChunks = n, total, len(bad)
	if repair {
		st.RemoveTemp()
		for h := range bad {
			st.Remove(h)
		}
	}

	badLayer := map[string]bool{}
	paths, _ := filepath.Glob(home.Path("layers", "*.layer"))
	for _, p := range paths {
		if layerOK(p, st, bad) {
			continue
		}
		name := strings.TrimSuffix(filepath.Base(p), ".layer")
		badLayer[name] = true
		res.BadLayers = append(res.BadLayers, "sha256:"+name)
		if repair {
			os.Remove(p)
		}
	}

	res.BadImages = checkImages(badLayer, repair)
	res.BadTags, err = checkTags(repair)
	return res, err
}

func badChunks(st *cas.Store, fraction float64) (map[[32]byte]bool, int, int) {
	var (
		mu    sync.Mutex
		bad   = map[[32]byte]bool{}
		n     int
		total int
		wg    sync.WaitGroup
		work  = make(chan [32]byte, 64)
	)
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for h := range work {
				if err := st.Verify(h); err != nil {
					mu.Lock()
					bad[h] = true
					mu.Unlock()
				}
			}
		})
	}
	st.Walk(func(h [32]byte, _ int64) error {
		total++
		if fraction < 1 && rand.Float64() >= fraction {
			return nil
		}
		n++
		work <- h
		return nil
	})
	close(work)
	wg.Wait()
	return bad, n, total
}

func layerOK(path string, st *cas.Store, bad map[[32]byte]bool) bool {
	entries, err := layer.Load(path)
	if err != nil {
		return false
	}
	for _, e := range entries {
		for _, c := range e.Chunks {
			if bad[c.Hash] || !st.Has(c.Hash) {
				return false
			}
		}
	}
	return true
}
