// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package progress

import (
	"fmt"
	"io"
)

type Layer struct {
	row     *Row
	compose bool
}

func (l *Layer) Waiting() { l.row.Status("waiting") }

func (l *Layer) Downloading(cur, total int64) {
	if l.row.state != Running {
		l.row.Start("fetching")
	}
	l.row.Bytes(cur, total)
	if l.compose {
		l.row.Info(fmt.Sprintf("%s / %s", human(cur), human(total)))
	}
}

func (l *Layer) Exists() { l.row.Finish(Cached, "already here") }

const OnDemand = "on demand"

func (l *Layer) Lazy(fetched int64) {
	l.row.Bytes(fetched, fetched)
	l.row.Info("")
	l.row.Finish(Done, OnDemand)
}

func (l *Layer) Done() {
	l.row.Info("")
	l.row.Finish(Done, "fetched")
}

type PullView struct{ *Board }

func NewPullView(out io.Writer, title string) *PullView {
	return &PullView{New(out, Pull, title)}
}

func (v *PullView) Message(string) {}

func (b *Board) Fetched() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	var n int64
	for _, r := range b.rows {
		if r.state == Done {
			n += r.total
		}
	}
	return n
}

func (v *PullView) Layer(id string, size int64) *Layer {
	r := v.Add(id, "queued")
	r.total = size
	return &Layer{row: r}
}

type SubPull struct {
	b       *Board
	compose bool
}

func NestedPull(b *Board) *SubPull { return &SubPull{b: b, compose: b.style == Compose} }

func (v *SubPull) Message(string) {}

func (v *SubPull) Layer(id string, size int64) *Layer {
	name := id
	if !v.compose {
		name = "layer " + id
	}
	r := v.b.Sub(name, "queued")
	r.total = size
	return &Layer{row: r, compose: v.compose}
}
