// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dockerapi

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/compat"
	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/lazy"
	"github.com/Gthamsrim1/kaiten/internal/registry"
)

func (s *Server) images(w http.ResponseWriter, r *http.Request, rest string) {
	switch {
	case rest == "/json":
		s.imageList(w)
	case rest == "/create" && r.Method == http.MethodPost:
		s.pull(w, r)
	case strings.HasSuffix(rest, "/json"):
		img, err := image.Get(strings.Trim(strings.TrimSuffix(rest, "/json"), "/"))
		if err != nil {
			failErr(w, err)
			return
		}
		reply(w, http.StatusOK, compat.Image(img))
	case strings.HasSuffix(rest, "/tag") && r.Method == http.MethodPost:
		img, err := image.Get(strings.Trim(strings.TrimSuffix(rest, "/tag"), "/"))
		if err != nil {
			failErr(w, err)
			return
		}
		name := r.URL.Query().Get("repo")
		if t := r.URL.Query().Get("tag"); t != "" {
			name += ":" + t
		}
		if err := image.Tag(name, img.ID); err != nil {
			failErr(w, err)
			return
		}
		w.WriteHeader(http.StatusCreated)
	case r.Method == http.MethodDelete:
		s.imageRemove(w, r, strings.Trim(rest, "/"))
	default:
		fail(w, http.StatusNotFound, "kaiten does not support "+r.Method+" /images"+rest)
	}
}

func (s *Server) imageList(w http.ResponseWriter) {
	imgs, err := image.List()
	if err != nil {
		failErr(w, err)
		return
	}
	out := []map[string]any{}
	for _, img := range imgs {
		tags := image.TagsOf(img.ID)
		if tags == nil {
			tags = []string{}
		}
		digests := img.RepoDigests
		if digests == nil {
			digests = []string{}
		}
		out = append(out, map[string]any{"Id": img.ID, "ParentId": "", "RepoTags": tags, "RepoDigests": digests,
			"Created": img.Created.Unix(), "Size": img.Size, "VirtualSize": img.Size, "SharedSize": -1,
			"Labels": img.Config.Labels, "Containers": -1})
	}
	reply(w, http.StatusOK, out)
}

func (s *Server) pull(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	ref := q.Get("fromImage")
	if t := q.Get("tag"); t != "" {
		if strings.HasPrefix(t, "sha256:") {
			ref += "@" + t
		} else {
			ref += ":" + t
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	enc := json.NewEncoder(w)
	enc.Encode(map[string]string{"status": "Pulling from " + ref})
	if _, err := registry.Pull(ref, io.Discard); err != nil {
		enc.Encode(map[string]any{"error": err.Error(), "errorDetail": map[string]string{"message": err.Error()}})
		return
	}
	enc.Encode(map[string]string{"status": "Status: Downloaded newer image for " + ref})
}

func (s *Server) imageRemove(w http.ResponseWriter, r *http.Request, name string) {
	img, err := image.Get(name)
	if err != nil {
		failErr(w, err)
		return
	}
	var out []map[string]string
	tags := image.TagsOf(img.ID)
	if ref, perr := image.ParseRef(name); perr == nil && len(tags) > 1 && !truthy(r, "force") {
		if _, err := image.Untag(ref.Name()); err == nil {
			reply(w, http.StatusOK, []map[string]string{{"Untagged": ref.Name()}})
			return
		}
	}
	err = container.WithLock(func() error {
		list, _ := container.List()
		for _, c := range list {
			if c.Config.ImageID == img.ID {
				return &usedError{c.Name}
			}
		}
		for _, t := range tags {
			image.Untag(t)
			out = append(out, map[string]string{"Untagged": t})
		}
		out = append(out, map[string]string{"Deleted": img.ID})
		err := image.Remove(img.ID)
		lazy.Cancel(img.ID)
		return err
	})
	if err != nil {
		failErr(w, err)
		return
	}
	reply(w, http.StatusOK, out)
}

type usedError struct{ name string }

func (e *usedError) Error() string { return "image is used by container " + e.name }
