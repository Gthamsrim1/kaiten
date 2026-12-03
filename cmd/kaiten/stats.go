// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/registry"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

type statsRow struct {
	Container string
	ID        string
	Name      string
	CPUPerc   string
	MemUsage  string
	MemPerc   string
	NetIO     string
	BlockIO   string
	PIDs      string
}

var statsHeaders = map[string]string{"Container": "CONTAINER", "ID": "CONTAINER ID", "Name": "NAME", "CPUPerc": "CPU %",
	"MemUsage": "MEM USAGE / LIMIT", "MemPerc": "MEM %", "NetIO": "NET I/O", "BlockIO": "BLOCK I/O", "PIDs": "PIDS"}

const statsTable = "table {{.ID}}\t{{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}\t{{.MemPerc}}\t{{.NetIO}}\t{{.BlockIO}}\t{{.PIDs}}"

func cmdStats(args []string) {
	cmd := newCommand("stats", "[OPTIONS] [CONTAINER...]")
	noStream := cmd.bool("no-stream", "print a single sample and exit")
	all := cmd.bool("a,all", "show all containers, not only running ones")
	format := cmd.string("format", "", "Go template, 'table TEMPLATE' or 'json'")
	names := cmd.parse(args)
	switch *format {
	case "":
		*format = statsTable
	case "json":
		*format = "{{json .}}"
	}
	for {
		list, _ := container.List()
		before := map[string]int64{}
		for _, c := range list {
			before[c.ID] = cgroupStat(c, "cpu.stat", "usage_usec")
		}
		time.Sleep(time.Second)
		var rows []any
		for _, c := range list {
			if (!*all && c.State.Status != container.Running) || (len(names) > 0 && !matches(c, names)) {
				continue
			}
			rows = append(rows, sample(c, before[c.ID]))
		}
		if !*noStream {
			fmt.Print("\033[H\033[2J")
		}
		printFormatted(*format, rows, statsHeaders)
		if *noStream {
			return
		}
	}
}

func sample(c *container.Container, cpuBefore int64) statsRow {
	r := statsRow{Container: c.ShortID(), ID: c.ShortID(), Name: c.Name, CPUPerc: "0.00%", MemUsage: "0B / 0B",
		MemPerc: "0.00%", NetIO: "0B / 0B", BlockIO: "0B / 0B", PIDs: "0"}
	if c.State.Status != container.Running {
		return r
	}
	r.CPUPerc = fmt.Sprintf("%.2f%%", float64(cgroupStat(c, "cpu.stat", "usage_usec")-cpuBefore)/1e4)
	mem, limit := cgroupStat(c, "memory.current", ""), c.Config.Memory
	if limit <= 0 {
		limit = memTotal()
	}
	r.MemUsage = registry.HumanSize(mem) + " / " + registry.HumanSize(limit)
	if limit > 0 {
		r.MemPerc = fmt.Sprintf("%.2f%%", float64(mem)*100/float64(limit))
	}
	if c.Config.Network != "host" {
		rx, tx := netIO(c.State.Pid)
		r.NetIO = registry.HumanSize(rx) + " / " + registry.HumanSize(tx)
	}
	rd, wr := blockIO(c)
	r.BlockIO = registry.HumanSize(rd) + " / " + registry.HumanSize(wr)
	r.PIDs = strconv.FormatInt(cgroupStat(c, "pids.current", ""), 10)
	return r
}

func netIO(pid int) (rx, tx int64) {
	data, _ := os.ReadFile(fmt.Sprintf("/proc/%d/net/dev", pid))
	for _, line := range strings.Split(string(data), "\n")[2:] {
		name, rest, ok := strings.Cut(line, ":")
		if f := strings.Fields(rest); ok && strings.TrimSpace(name) != "lo" && len(f) > 8 {
			r, _ := strconv.ParseInt(f[0], 10, 64)
			t, _ := strconv.ParseInt(f[8], 10, 64)
			rx, tx = rx+r, tx+t
		}
	}
	return rx, tx
}

func blockIO(c *container.Container) (read, write int64) {
	if dir, err := runtime.CgroupDir(c); err == nil {
		if data, err := os.ReadFile(filepath.Join(dir, "io.stat")); err == nil {
			for _, kv := range strings.Fields(string(data)) {
				k, v, _ := strings.Cut(kv, "=")
				n, _ := strconv.ParseInt(v, 10, 64)
				switch k {
				case "rbytes":
					read += n
				case "wbytes":
					write += n
				}
			}
			return read, write
		}
	}
	for pid := range containerPids(c) {
		read += procIO(pid, "read_bytes")
		write += procIO(pid, "write_bytes")
	}
	return read, write
}
