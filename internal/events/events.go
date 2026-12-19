// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package events

import (
	"encoding/json"
	"maps"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/logfile"
)

const maxSize = 4 << 20

type Event struct {
	Type     string
	Action   string
	Actor    Actor
	Time     int64 `json:"time"`
	TimeNano int64 `json:"timeNano"`
}

type Actor struct {
	ID         string
	Attributes map[string]string
}

func path() string { return home.Path("events.log") }

func Record(kind, action, id string, attributes map[string]string) {
	unlock, err := home.Lock("events")
	if err != nil {
		return
	}
	defer unlock()
	w, err := logfile.Open(path(), maxSize, 2)
	if err != nil {
		return
	}
	defer w.Close()
	data, _ := json.Marshal(Event{Type: kind, Action: action, Actor: Actor{ID: id, Attributes: attributes}})
	w.Event(string(data))
}

func Named(name string, attributes ...string) map[string]string {
	out := map[string]string{"name": name}
	for i := 0; i+1 < len(attributes); i += 2 {
		out[attributes[i]] = attributes[i+1]
	}
	return out
}

func With(labels map[string]string, attributes map[string]string) map[string]string {
	out := maps.Clone(labels)
	if out == nil {
		return attributes
	}
	maps.Copy(out, attributes)
	return out
}

func Read(since, until time.Time, out func(Event) error) error {
	o := logfile.Options{Tail: -1, Since: since, Until: until, Events: true, Follow: until.IsZero() || until.After(time.Now())}
	if since.IsZero() {
		o.Tail = 0
	}
	if !until.IsZero() {
		o.Done = func() bool { return time.Now().After(until) }
	}
	return logfile.Read(path(), o, func(l logfile.Entry) error {
		var e Event
		if json.Unmarshal([]byte(strings.TrimSpace(string(l.Line))), &e) != nil {
			return nil
		}
		e.Time, e.TimeNano = l.Time.Unix(), l.Time.UnixNano()
		return out(e)
	})
}
