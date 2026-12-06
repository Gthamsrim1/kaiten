// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"io"
	"os"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/registry"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

func cmdSave(args []string) {
	cmd := newCommand("save", "[OPTIONS] IMAGE [IMAGE...]")
	output := cmd.string("o,output", "", "write to a file instead of stdout")
	names := cmd.parse(args)
	if len(names) == 0 {
		cmd.Usage()
		os.Exit(1)
	}
	var w io.Writer = os.Stdout
	if *output != "" {
		f, err := os.Create(*output)
		if err != nil {
			fatal(err)
		}
		defer f.Close()
		w = f
	} else if isTerminal(os.Stdout) {
		fatalf("refusing to write an archive to a terminal: use -o or redirect")
	}
	if err := image.SaveArchive(w, names); err != nil {
		fatal(err)
	}
}

func cmdLoad(args []string) {
	cmd := newCommand("load", "[OPTIONS]")
	input := cmd.string("i,input", "", "read from a tar archive file instead of stdin")
	cmd.parse(args)

	f := os.Stdin
	if *input != "" {
		var err error
		if f, err = os.Open(*input); err != nil {
			fatal(err)
		}
		defer f.Close()
	} else {
		os.MkdirAll(home.Path("tmp"), 0o755)
		tmp, err := os.CreateTemp(home.Path("tmp"), "load-")
		if err != nil {
			fatal(err)
		}
		defer os.Remove(tmp.Name())
		if _, err := io.Copy(tmp, os.Stdin); err != nil {
			fatal(err)
		}
		f = tmp
	}
	imgs, err := image.LoadArchive(f)
	if err != nil {
		fatal(err)
	}
	for _, img := range imgs {
		for _, t := range image.TagsOf(img.ID) {
			fmt.Println(good("●"), "loaded", t)
		}
		if len(image.TagsOf(img.ID)) == 0 {
			fmt.Println(good("●"), "loaded", image.ShortID(img.ID))
		}
	}
}

func cmdPush(args []string) {
	cmd := newCommand("push", "[OPTIONS] IMAGE[:TAG]")
	compression := cmd.string("compression", "gzip", "layer compression: gzip, or zstd:chunked so kaiten and podman can start the image before it is pulled (needs Docker 23 or newer to pull)")
	names := cmd.parse(args)
	if len(names) != 1 {
		fatalf("push requires exactly one image")
	}
	if *compression != "gzip" && *compression != "zstd:chunked" {
		fatalf("--compression must be gzip or zstd:chunked")
	}
	img, err := image.Get(names[0])
	if err != nil {
		fatal(err)
	}
	if err := registry.PushAs(img, names[0], *compression == "zstd:chunked", os.Stdout); err != nil {
		fatal(err)
	}
}

func cmdCommit(args []string) {
	cmd := newCommand("commit", "[OPTIONS] CONTAINER [REPOSITORY[:TAG]]")
	var changes image.Changes
	lines := cmd.list("c,change", "apply a Dockerfile instruction: CMD, ENTRYPOINT, ENV, EXPOSE, LABEL, USER, VOLUME, WORKDIR, STOPSIGNAL")
	cmd.StringVar(&changes.Comment, "m", "", "commit message")
	cmd.StringVar(&changes.Comment, "message", "", "commit message")
	cmd.StringVar(&changes.Author, "a", "", "author")
	cmd.StringVar(&changes.Author, "author", "", "author")
	rest := cmd.parse(args)
	if len(rest) < 1 || len(rest) > 2 {
		fatalf("commit requires a container and an optional name")
	}
	c, err := container.Find(rest[0])
	if err != nil {
		fatal(err)
	}
	tag := ""
	if len(rest) == 2 {
		tag = rest[1]
	}
	changes.Lines = *lines
	cfg := image.Config{}
	for _, l := range changes.Lines {
		if err := image.ApplyChange(&cfg, l); err != nil {
			fatal(err)
		}
	}
	id, err := runtime.Commit(c, tag, changes)
	if err != nil {
		fatal(err)
	}
	fmt.Println(id)
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
