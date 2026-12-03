// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package container

import (
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/home"
)

func refresh(c *Container) {
	if c.State.Status != Running && c.State.Status != Paused && c.State.Status != Restarting {
		return
	}
	if c.State.ShimPid > 0 && Alive(c.State.ShimPid, c.ID) {
		return
	}
	var latest State
	if home.ReadJSON(Dir(c.ID, "state.json"), &latest) == nil && latest.Status != Running && latest.Status != Paused && latest.Status != Restarting {
		c.State = latest
		return
	}
	c.State.Status = Exited
	c.State.ExitCode = 255
	if c.State.FinishedAt.IsZero() {
		c.State.FinishedAt = time.Now()
	}
	c.State.Error = "the container's supervisor (shim) died"
	SaveState(c.ID, c.State)
}

func StoppedByUser(id string) bool {
	_, err := os.Stat(Dir(id, "stopped"))
	return err == nil
}

func Alive(pid int, id string) bool {
	cmdline, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	return err == nil && strings.Contains(string(cmdline), id)
}

var (
	adjectives = strings.Fields("brave calm clever cool eager fervent gentle happy jolly keen lucid mighty nifty quirky serene sharp swift tender vivid witty zealous bold crisp dreamy elastic frosty")
	nouns      = strings.Fields("turing hopper lovelace knuth ritchie thompson torvalds dijkstra hamilton liskov babbage curie noether ramanujan tesla shannon lamport perlman wozniak goldberg kay backus mccarthy")
)

func randomName(taken map[string]bool) string {
	for i := 0; ; i++ {
		n := adjectives[rand.IntN(len(adjectives))] + "_" + nouns[rand.IntN(len(nouns))]
		if i > 100 {
			n += strconv.Itoa(i)
		}
		if !taken[n] {
			return n
		}
	}
}
