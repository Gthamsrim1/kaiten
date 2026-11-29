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
}

func newFake(t *testing.T, auth string) *fakeRegistry {
	f := &fakeRegistry{t: t, blobs: map[string][]byte{}, manifests: map[string][]byte{},
		types: map[string]string{}, auth: auth, user: "u", pass: "p", gets: map[string]int{}}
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
	return d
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
	case parts[n-2] == "blobs" && parts[n-1] == "uploads":
		f.uploads++
		w.Header().Set("Location", fmt.Sprintf("/v2/%s/blobs/uploads/%d?state=x", strings.Join(parts[:n-2], "/"), f.uploads))
		w.WriteHeader(http.StatusAccepted)
	case parts[n-3] == "blobs" && parts[n-2] == "uploads":
		body, _ := io.ReadAll(r.Body)
		if want := r.URL.Query().Get("digest"); sha(body) != want || r.URL.Query().Get("state") != "x" {
			http.Error(w, "digest mismatch", http.StatusBadRequest)
			return
		}
		f.blobs[sha(body)] = body
		w.WriteHeader(http.StatusCreated)
	case parts[n-2] == "blobs":
		body, ok := f.blobs[parts[n-1]]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Method == "GET" {
			f.gets[parts[n-1]]++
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
