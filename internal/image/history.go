// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package image

import "time"

type History struct {
	Created   time.Time `json:"created,omitzero"`
	CreatedBy string    `json:"created_by,omitempty"`
	Author    string    `json:"author,omitempty"`
	Comment   string    `json:"comment,omitempty"`
	Empty     bool      `json:"empty_layer,omitempty"`
}

func (img *Image) LayerHistory() []History {
	layers := 0
	for _, h := range img.History {
		if !h.Empty {
			layers++
		}
	}
	if layers == len(img.Layers) {
		return append([]History(nil), img.History...)
	}
	return make([]History, len(img.Layers))
}

func Record(history []History, before, after int, by string) []History {
	now := time.Now().UTC()
	if after <= before {
		return append(history, History{Created: now, CreatedBy: by, Empty: true})
	}
	for range after - before {
		history = append(history, History{Created: now, CreatedBy: by})
	}
	return history
}
