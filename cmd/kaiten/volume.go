// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

func cmdVolume(args []string) {
	if len(args) == 0 {
		fatalf("usage: kaiten volume create|ls|rm|inspect|prune")
	}
	switch args[0] {
	case "create":
		cmd := newCommand("volume create", "[OPTIONS] NAME...")
		labels := cmd.list("l,label", "set metadata (key=value)")
		names := cmd.parse(args[1:])
		meta := map[string]string{}
		for _, l := range *labels {
			k, v, _ := strings.Cut(l, "=")
			meta[k] = v
		}
		for _, n := range names {
			if _, err := container.CreateVolume(n, meta); err != nil {
				fatal(err)
			}
			fmt.Println(n)
		}
	case "ls", "list":
		volumeList(args[1:])
	case "inspect":
		var out []any
		for _, n := range args[1:] {
			if err := container.CheckVolumeName(n); err != nil {
				fatal(err)
			}
			v, err := container.ReadVolume(n)
			if err != nil {
				v = &container.Volume{Name: n}
			}
			out = append(out, map[string]any{"Name": n, "Driver": "local", "Mountpoint": container.VolumeDir(n),
				"CreatedAt": v.Created, "Labels": v.Labels})
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.Encode(out)
	case "rm", "remove":
		for _, n := range newCommand("volume rm", "NAME...").parse(args[1:]) {
			removeVolume(n)
		}
	case "prune":
		cmd := newCommand("volume prune", "[OPTIONS]")
		all := cmd.bool("a,all", "also remove volumes of projects and build caches, and volumes made by older kaiten")
		cmd.parse(args[1:])
		for _, n := range volumes() {
			if len(volumeUsers(n)) == 0 && (*all || prunable(n)) {
				removeVolume(n)
			}
		}
	default:
		fatalf("unknown volume command %q", args[0])
	}
}

func prunable(name string) bool {
	v, err := container.ReadVolume(name)
	return err == nil && !v.Owned()
}

func owner(name string) string {
	v, err := container.ReadVolume(name)
	switch {
	case err != nil:
		return dimmed("unknown")
	case v.Labels[container.LabelProject] != "":
		return "project " + v.Labels[container.LabelProject]
	case v.Labels[container.LabelCache] != "":
		return "build cache " + v.Labels[container.LabelCache]
	}
	return ""
}

func volumes() []string {
	dirs, _ := filepath.Glob(home.Path("volumes", "*"))
	var out []string
	for _, d := range dirs {
		out = append(out, filepath.Base(d))
	}
	return out
}

func volumeUsers(name string) []string {
	list, _ := container.List()
	var out []string
	for _, c := range list {
		for _, m := range c.Config.Mounts {
			if m.Type == "volume" && m.Source == name {
				out = append(out, c.Name)
			}
		}
	}
	return out
}

func removeVolume(n string) {
	if err := container.CheckVolumeName(n); err != nil {
		fatal(err)
	}
	if users := volumeUsers(n); len(users) > 0 {
		fatalf("volume %s is in use by container %s", n, users[0])
	}
	if err := runtime.Remove(home.Path("volumes", n)); err != nil {
		fatal(err)
	}
	fmt.Println(n)
}

type volumeRow struct {
	Name       string
	Driver     string
	Mountpoint string
	Owner      string
	labels     map[string]string
}

func (r volumeRow) Labels() string {
	return psRow{c: &container.Container{Config: container.Config{Labels: r.labels}}}.Labels()
}
func (r volumeRow) Label(name string) string { return r.labels[name] }

func volumeList(args []string) {
	cmd := newCommand("volume ls", "[OPTIONS]")
	quiet := cmd.bool("q,quiet", "only print volume names")
	format := cmd.string("format", "", "Go template, 'table TEMPLATE' or 'json'")
	filterList := cmd.list("f,filter", "filter: name, label, dangling")
	cmd.parse(args)
	f := parseFilters(*filterList)
	f.check("name", "label", "dangling")
	var rows []any
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 3, ' ', 0)
	if !*quiet && *format == "" {
		fmt.Fprintln(w, "DRIVER\tVOLUME NAME\tOWNER")
	}
	for _, n := range volumes() {
		var labels map[string]string
		if v, err := container.ReadVolume(n); err == nil {
			labels = v.Labels
		}
		if !f.any("name", func(v string) bool { return strings.Contains(n, v) }) || !allLabels(labels, f["label"]) ||
			!f.any("dangling", func(v string) bool { return (v == "true") == (len(volumeUsers(n)) == 0) }) {
			continue
		}
		switch {
		case *quiet:
			fmt.Println(n)
		case *format != "":
			rows = append(rows, volumeRow{Name: n, Driver: "local", Mountpoint: container.VolumeDir(n), Owner: owner(n), labels: labels})
		default:
			fmt.Fprintf(w, "local\t%s\t%s\n", n, owner(n))
		}
	}
	w.Flush()
	if *format == "json" {
		*format = "{{json .}}"
	}
	if *format != "" {
		printFormatted(*format, rows, map[string]string{"Name": "VOLUME NAME", "Driver": "DRIVER", "Mountpoint": "MOUNTPOINT", "Owner": "OWNER"})
	}
}
