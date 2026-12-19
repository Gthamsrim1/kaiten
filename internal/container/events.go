// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package container

import "github.com/Gthamsrim1/kaiten/internal/events"

func (c *Container) Event(action string, attributes ...string) {
	attrs := events.Named(c.Name, append([]string{"image", c.Config.Image}, attributes...)...)
	events.Record("container", action, c.ID, events.With(c.Config.Labels, attrs))
}
