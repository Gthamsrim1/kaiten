// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"path"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/progress"
)

var imageHeaders = map[string]string{"ID": "IMAGE ID", "Repository": "REPOSITORY", "Tag": "TAG", "Digest": "DIGEST",
	"CreatedSince": "CREATED", "CreatedAt": "CREATED AT", "Size": "SIZE", "Containers": "CONTAINERS"}

type imageRow struct {
	ID         string
	Repository string
	Tag        string
	Digest     string
	CreatedAt  string
	Size       string
	Containers int
	created    time.Time
}

func newImageRow(img *image.Image, name, id string, users int) imageRow {
	repo, tag := "<none>", "<none>"
	if name != "<none>:<none>" {
		if i := strings.LastIndex(name, ":"); i > strings.LastIndex(name, "/") {
			repo, tag = name[:i], name[i+1:]
		} else {
			repo = name
		}
	}
	digest := "<none>"
	if len(img.RepoDigests) > 0 {
		_, digest, _ = strings.Cut(img.RepoDigests[0], "@")
	}
	return imageRow{ID: id, Repository: repo, Tag: tag, Digest: digest, Size: progress.Human(img.Size),
		CreatedAt: img.Created.Format("2006-01-02 15:04:05 -0700 MST"), Containers: users, created: img.Created}
}

func (r imageRow) CreatedSince() string {
	if r.created.Unix() <= 0 {
		return "unknown"
	}
	return humanDuration(time.Since(r.created)) + " ago"
}

func imageMatch(img *image.Image, names []string, f filters) bool {
	if !f.any("dangling", func(v string) bool { return (v == "true") == (len(names) == 0) }) {
		return false
	}
	if !f.any("reference", func(v string) bool {
		for _, n := range names {
			short := strings.TrimPrefix(strings.TrimPrefix(n, "docker.io/"), "library/")
			for _, cand := range []string{n, short, strings.Split(short, ":")[0], strings.Split(n, ":")[0]} {
				if ok, _ := path.Match(v, cand); ok {
					return true
				}
			}
		}
		return false
	}) {
		return false
	}
	return allLabels(img.Config.Labels, f["label"])
}
