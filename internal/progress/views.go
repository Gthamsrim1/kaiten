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

func (l *Layer) Waiting() { l.row.Status("Waiting") }

func (l *Layer) Downloading(cur, total int64) {
	if l.row.state != Running {
		l.row.Start("Downloading")
	}
	l.row.Bytes(cur, total)
	if l.compose {
		l.row.b.mu.Lock()
		l.row.status = fmt.Sprintf("Downloading %s/%s", human(cur), human(total))
		l.row.b.mu.Unlock()
	}
}

func (l *Layer) Exists() { l.row.Finish(Done, "Already exists") }
func (l *Layer) Done()   { l.row.Finish(Done, "Pull complete") }

type PullView struct{ *Board }

func NewPullView(out io.Writer) *PullView { return &PullView{New(out, Pull, "")} }

func (v *PullView) Message(s string) { v.Printf("%s\n", s) }

func (v *PullView) Layer(id string, size int64) *Layer {
	return &Layer{row: v.Add(id, "Pulling fs layer")}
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
		name = "sha256:" + id
	}
	return &Layer{row: v.b.Sub(name, "Pulling fs layer"), compose: v.compose}
}
