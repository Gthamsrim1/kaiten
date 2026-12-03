// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package logfile

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const Event = "event"

type Entry struct {
	Time    time.Time
	Stream  string
	Partial bool
	Line    []byte
}

func Parse(line []byte) Entry {
	line = bytes.TrimSuffix(line, []byte{'\n'})
	legacy := Entry{Stream: "stdout", Line: line}
	ts, rest, ok := bytes.Cut(line, []byte{' '})
	if !ok || len(ts) < 20 || ts[4] != '-' {
		return legacy
	}
	t, err := time.Parse(time.RFC3339Nano, string(ts))
	if err != nil {
		return legacy
	}
	stream, rest, ok := bytes.Cut(rest, []byte{' '})
	if !ok || len(rest) < 2 || (rest[0] != 'F' && rest[0] != 'P') || rest[1] != ' ' {
		return legacy
	}
	return Entry{Time: t, Stream: string(stream), Partial: rest[0] == 'P', Line: rest[2:]}
}

func Files(path string) []string {
	matches, _ := filepath.Glob(path + ".*")
	type rotated struct {
		name string
		n    int
	}
	var list []rotated
	for _, m := range matches {
		if n, err := strconv.Atoi(strings.TrimPrefix(m, path+".")); err == nil && n > 0 {
			list = append(list, rotated{m, n})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].n > list[j].n })
	var out []string
	for _, r := range list {
		out = append(out, r.name)
	}
	if _, err := os.Stat(path); err == nil {
		out = append(out, path)
	}
	return out
}
