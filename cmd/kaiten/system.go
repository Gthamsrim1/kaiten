// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"text/tabwriter"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/layer"
	"github.com/Gthamsrim1/kaiten/internal/progress"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

func cmdVolume(args []string) {
	if len(args) == 0 {
		fatalf("usage: kaiten volume create|ls|rm|inspect|prune")
	}
	switch args[0] {
	case "create":
		for _, n := range args[1:] {
			if err := os.MkdirAll(container.VolumeDir(n), 0o755); err != nil {
				fatal(err)
			}
			fmt.Println(n)
		}
	case "ls", "list":
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 3, ' ', 0)
		fmt.Fprintln(w, "DRIVER\tVOLUME NAME")
		for _, v := range volumes() {
			fmt.Fprintf(w, "local\t%s\n", v)
		}
		w.Flush()
	case "inspect":
		for _, n := range args[1:] {
			fmt.Printf("{\"Name\": %q, \"Mountpoint\": %q}\n", n, container.VolumeDir(n))
		}
	case "rm", "remove":
		for _, n := range args[1:] {
			removeVolume(n)
		}
	case "prune":
		for _, v := range volumes() {
			if len(volumeUsers(v)) == 0 {
				removeVolume(v)
			}
		}
	default:
		fatalf("unknown volume command %q", args[0])
	}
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
	if users := volumeUsers(n); len(users) > 0 {
		fatalf("volume %s is in use by container %s", n, users[0])
	}
	if err := runtime.Remove(home.Path("volumes", n)); err != nil {
		fatal(err)
	}
	fmt.Println(n)
}

func cmdSystem(args []string) {
	if len(args) == 0 {
		fatalf("usage: kaiten system df|prune|info|check")
	}
	switch args[0] {
	case "df":
		systemDF()
	case "prune":
		list, _ := container.List()
		for _, c := range list {
			if c.State.Status == container.Exited || c.State.Status == container.Created {
				if err := removeContainer(c, false); err == nil {
					fmt.Println(dimmed("○"), "removed container", c.Name)
				}
			}
		}
		cmdImagePrune(args[1:])
	case "info":
		cmdInfo()
	case "check":
		systemCheck(args[1:])
	default:
		fatalf("unknown system command %q", args[0])
	}
}

func systemDF() {
	logical, onDisk, err := image.Usage()
	if err != nil {
		fatal(err)
	}
	imgs, _ := image.List()
	list, _ := container.List()
	fmt.Println()
	table("  ", [][]string{
		{accent("images"), fmt.Sprint(len(imgs)), progress.Human(onDisk) + dimmed(" on disk"), dimmed(progress.Human(logical) + " unpacked")},
		{accent("containers"), fmt.Sprint(len(list)), progress.Human(dirSize(home.Path("containers"))) + dimmed(" on disk"), ""},
		{accent("volumes"), fmt.Sprint(len(volumes())), progress.Human(dirSize(home.Path("volumes"))) + dimmed(" on disk"), ""},
	})
	if logical > 0 && onDisk < logical {
		fmt.Println()
		fmt.Println(dimmed(fmt.Sprintf("  shared chunks and zstd keep images at %.0f%% of their unpacked size", 100*float64(onDisk)/float64(logical))))
	}
}

func dirSize(dir string) int64 {
	var n int64
	filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info.Mode().IsRegular() {
			n += info.Size()
		}
		return nil
	})
	return n
}

func cmdInfo() {
	_, nsErr := os.Stat("/usr/bin/newuidmap")
	yes := func(ok bool, what string) string {
		if ok {
			return good("●") + " " + what
		}
		return bad("✕") + " " + what
	}
	fmt.Println(accent(banner))
	table("  ", [][]string{
		{dimmed("version"), version},
		{dimmed("store"), home.Dir()},
		{dimmed("storage"), "chunk store (zstd) → FUSE → overlayfs"},
		{dimmed("rootless"), yes(true, "no daemon, no root")},
		{dimmed("uid range"), yes(nsErr == nil, "newuidmap for multi-user images")},
		{dimmed("network"), yes(lookPathOK("pasta"), "pasta for private networks and ports")},
	})
	fmt.Println()
}

func cmdImport(args []string) {
	cmd := newCommand("import", "DIR|TARBALL|- [REPOSITORY[:TAG]]")
	rest := cmd.parse(args)
	if len(rest) == 0 {
		cmd.Usage()
		os.Exit(1)
	}
	unlock, err := home.RLock("store")
	if err != nil {
		fatal(err)
	}
	defer unlock()
	st, err := image.Objects()
	if err != nil {
		fatal(err)
	}

	var entries []layer.Entry
	if info, err := os.Stat(rest[0]); err == nil && info.IsDir() {
		entries, err = layer.FromDir(rest[0], st)
		if err != nil {
			fatal(err)
		}
	} else {
		r, err := openTar(rest[0])
		if err != nil {
			fatal(err)
		}
		if entries, err = layer.FromTar(r, st); err != nil {
			fatal(err)
		}
	}
	st.Sync()
	img, err := image.NewLocal(nil, [][]layer.Entry{entries}, image.Config{Cmd: []string{"/bin/sh"}})
	if err != nil {
		fatal(err)
	}
	if len(rest) > 1 {
		if err := image.Tag(rest[1], img.ID); err != nil {
			fatal(err)
		}
	}
	fmt.Println(img.ID)
}

func openTar(path string) (io.Reader, error) {
	var f io.Reader = os.Stdin
	if path != "-" {
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		f = file
	}
	return layer.Decompress(bufio.NewReader(f))
}
