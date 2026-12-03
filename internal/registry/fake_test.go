// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

type fakeRegistry struct {
	t         *testing.T
	srv       *httptest.Server
	mu        sync.Mutex
	blobs     map[string][]byte
	manifests map[string][]byte
	types     map[string]string
	auth      string
	user      string
	pass      string
	gets      map[string]int
	uploads   int
	strict    bool
	published map[string]bool
	repos     map[string]map[string]bool
	pending   map[string][]byte
	mounts    int
	patches   int
	cutAfter  int
	ranges    int
	ranged    int
	full      int
}

func newFake(t *testing.T, auth string) *fakeRegistry {
	f := &fakeRegistry{t: t, blobs: map[string][]byte{}, manifests: map[string][]byte{},
		types: map[string]string{}, auth: auth, user: "u", pass: "p", gets: map[string]int{},
		published: map[string]bool{}, repos: map[string]map[string]bool{}, pending: map[string][]byte{}}
	f.srv = httptest.NewServer(f)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeRegistry) host() string { return strings.TrimPrefix(f.srv.URL, "http://") }

func sha(b []byte) string {
	s := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(s[:])
}

func (f *fakeRegistry) addBlob(b []byte) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	d := sha(b)
	f.blobs[d] = b
	f.published[d] = true
	return d
}

func (f *fakeRegistry) visible(repo, d string) bool {
	_, ok := f.blobs[d]
	return ok && (!f.strict || f.published[d] || f.repos[repo][d])
}

func (f *fakeRegistry) own(repo, d string) {
	if f.repos[repo] == nil {
		f.repos[repo] = map[string]bool{}
	}
	f.repos[repo][d] = true
}

func (f *fakeRegistry) addManifest(ref, mediaType string, body []byte) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	d := sha(body)
	f.manifests[ref], f.manifests[d] = body, body
	f.types[ref], f.types[d] = mediaType, mediaType
	return d
}

func (f *fakeRegistry) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/token" {
		if f.auth == "bearer" && f.user != "" {
			if u, p, ok := r.BasicAuth(); ok && (u != f.user || p != f.pass) {
				http.Error(w, "bad credentials", http.StatusUnauthorized)
				return
			}
		}
		fmt.Fprint(w, `{"token":"secret-token"}`)
		return
	}
	if !f.authorized(r) {
		if f.auth == "basic" {
			w.Header().Set("WWW-Authenticate", `Basic realm="fake"`)
		} else {
			w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer realm="%s/token",service="fake",scope="x"`, f.srv.URL))
		}
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/v2/"), "/"), "/")
	n := len(parts)
	if n < 3 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case parts[n-2] == "manifests" && r.Method == "PUT":
		body, _ := io.ReadAll(r.Body)
		d := sha(body)
		f.manifests[parts[n-1]], f.manifests[d] = body, body
		f.types[parts[n-1]], f.types[d] = r.Header.Get("Content-Type"), r.Header.Get("Content-Type")
		w.WriteHeader(http.StatusCreated)
	case parts[n-2] == "manifests":
		body, ok := f.manifests[parts[n-1]]
		if !ok {
			http.Error(w, `{"errors":[{"code":"MANIFEST_UNKNOWN"}]}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", f.types[parts[n-1]])
		w.Write(body)
	case parts[n-2] == "blobs" && parts[n-1] == "uploads" && r.URL.Query().Get("mount") != "":
		repo, d := strings.Join(parts[:n-2], "/"), r.URL.Query().Get("mount")
		if from := r.URL.Query().Get("from"); f.repos[from][d] {
			f.own(repo, d)
			f.mounts++
			w.WriteHeader(http.StatusCreated)
			return
		}
		f.uploads++
		w.Header().Set("Location", fmt.Sprintf("/v2/%s/blobs/uploads/%d?state=x", repo, f.uploads))
		w.WriteHeader(http.StatusAccepted)
	case parts[n-2] == "blobs" && parts[n-1] == "uploads":
		f.uploads++
		w.Header().Set("Location", fmt.Sprintf("/v2/%s/blobs/uploads/%d?state=x", strings.Join(parts[:n-2], "/"), f.uploads))
		w.WriteHeader(http.StatusAccepted)
	case parts[n-3] == "blobs" && parts[n-2] == "uploads" && r.Method == "DELETE":
		delete(f.pending, parts[n-1])
		w.WriteHeader(http.StatusNoContent)
	case parts[n-3] == "blobs" && parts[n-2] == "uploads" && r.Method == "PATCH":
		chunk, _ := io.ReadAll(r.Body)
		if want := fmt.Sprintf("%d-%d", len(f.pending[parts[n-1]]), len(f.pending[parts[n-1]])+len(chunk)-1); r.Header.Get("Content-Range") != want {
			http.Error(w, "bad range", http.StatusRequestedRangeNotSatisfiable)
			return
		}
		f.pending[parts[n-1]] = append(f.pending[parts[n-1]], chunk...)
		f.patches++
		w.Header().Set("Location", r.URL.Path+"?state=x")
		w.WriteHeader(http.StatusAccepted)
	case parts[n-3] == "blobs" && parts[n-2] == "uploads":
		rest, _ := io.ReadAll(r.Body)
		body := append(f.pending[parts[n-1]], rest...)
		delete(f.pending, parts[n-1])
		if want := r.URL.Query().Get("digest"); sha(body) != want || r.URL.Query().Get("state") != "x" {
			http.Error(w, "digest mismatch", http.StatusBadRequest)
			return
		}
		f.blobs[sha(body)] = body
		f.own(strings.Join(parts[:n-3], "/"), sha(body))
		w.WriteHeader(http.StatusCreated)
	case parts[n-2] == "blobs":
		body := f.blobs[parts[n-1]]
		if !f.visible(strings.Join(parts[:n-2], "/"), parts[n-1]) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Method == "GET" {
			f.gets[parts[n-1]]++
			if rng, ok := strings.CutPrefix(r.Header.Get("Range"), "bytes="); ok {
				from, to := 0, len(body)-1
				fmt.Sscanf(rng, "%d-%d", &from, &to)
				f.ranges++
				f.ranged += to + 1 - from
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, to, len(body)))
				w.WriteHeader(http.StatusPartialContent)
				w.Write(body[from : to+1])
				return
			}
			if f.cutAfter > 0 && len(body) > f.cutAfter && body[0] == 0x1f {
				w.Header().Set("Content-Length", strconv.Itoa(len(body)))
				w.Write(body[:f.cutAfter])
				w.(http.Flusher).Flush()
				f.cutAfter = 0
				panic(http.ErrAbortHandler)
			}
			f.full++
			w.Write(body)
		}
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeRegistry) authorized(r *http.Request) bool {
	switch f.auth {
	case "bearer":
		return r.Header.Get("Authorization") == "Bearer secret-token"
	case "basic":
		u, p, ok := r.BasicAuth()
		return ok && u == f.user && p == f.pass
	}
	return true
}

func (f *fakeRegistry) layerGets() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for d, c := range f.gets {
		if len(f.blobs[d]) > 1 && f.blobs[d][0] == 0x1f && f.blobs[d][1] == 0x8b {
			n += c
		}
	}
	return n
}
