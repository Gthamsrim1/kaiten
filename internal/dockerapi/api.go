// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dockerapi

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/image"
)

const APIVersion = "1.43"

type Server struct {
	Version string
	Create  func(name string, args []string) (*container.Container, error)

	mu    sync.Mutex
	execs map[string]*execJob
	exits map[string]int
}

var versioned = regexp.MustCompile(`^/v[0-9]+\.[0-9]+/`)

func (s *Server) Listen(socket string) (net.Listener, error) {
	if err := os.MkdirAll(filepath.Dir(socket), 0o700); err != nil {
		return nil, err
	}
	os.Remove(socket)
	l, err := net.Listen("unix", socket)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(socket, 0o600); err != nil {
		l.Close()
		return nil, err
	}
	return l, nil
}

func (s *Server) Serve(l net.Listener) error {
	s.execs, s.exits = map[string]*execJob{}, map[string]int{}
	return http.Serve(l, s)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := versioned.ReplaceAllString(r.URL.Path, "/")
	w.Header().Set("Api-Version", APIVersion)
	w.Header().Set("Ostype", "linux")
	w.Header().Set("Server", "kaiten/"+s.Version)
	parts := strings.Split(strings.Trim(path, "/"), "/")
	switch {
	case parts[0] == "_ping":
		w.Header().Set("Cache-Control", "no-cache")
		if r.Method != http.MethodHead {
			w.Write([]byte("OK"))
		}
	case path == "/version":
		s.version(w)
	case path == "/info":
		s.info(w)
	case parts[0] == "containers":
		s.containers(w, r, parts[1:])
	case parts[0] == "exec" && len(parts) == 3:
		s.exec(w, r, parts[1], parts[2])
	case parts[0] == "images":
		s.images(w, r, strings.TrimPrefix(path, "/images"))
	default:
		fail(w, http.StatusNotFound, "kaiten does not support "+r.Method+" "+path)
	}
}

func (s *Server) removedExit(ref string) (int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, code := range s.exits {
		if strings.HasPrefix(id, ref) {
			return code, true
		}
	}
	return 0, false
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) {
	reply(w, status, map[string]string{"message": msg})
}

func failErr(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	msg := err.Error()
	switch {
	case errors.Is(err, container.ErrNotFound), errors.Is(err, image.ErrNotFound):
		status = http.StatusNotFound
	case strings.Contains(msg, "already in use"), strings.Contains(msg, "is running"),
		strings.Contains(msg, "is used by"), strings.Contains(msg, "not running"):
		status = http.StatusConflict
	}
	fail(w, status, msg)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.ContentLength == 0 {
		return true
	}
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

func truthy(r *http.Request, key string) bool {
	v := r.URL.Query().Get(key)
	return v == "1" || v == "true" || v == "True"
}
