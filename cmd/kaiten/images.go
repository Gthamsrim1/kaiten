// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bufio"
	"fmt"
	"os"
	goruntime "runtime"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/lazy"
	"github.com/Gthamsrim1/kaiten/internal/progress"
	"github.com/Gthamsrim1/kaiten/internal/registry"
)

func imageGet(name string) (*image.Image, error) { return image.Get(name) }

func cmdPull(args []string) {
	names := newCommand("pull", "IMAGE[:TAG]").parse(args)
	if len(names) != 1 {
		fatalf("pull requires exactly one image")
	}
	if _, err := registry.Pull(names[0], os.Stdout); err != nil {
		fatal(err)
	}
}

func cmdImages(args []string) {
	if len(args) > 0 && args[0] == "df" {
		cmdImagesDF(args[1:])
		return
	}
	cmd := newCommand("images", "[OPTIONS] [REPOSITORY[:TAG]]")
	quiet := cmd.bool("q,quiet", "only print image IDs")
	showAll := cmd.bool("a,all", "also show intermediate build images")
	format := cmd.string("format", "", "Go template, 'table TEMPLATE' or 'json'")
	filterList := cmd.list("f,filter", "filter: dangling, reference, label")
	noTrunc := cmd.bool("no-trunc", "do not truncate IDs")
	rest := cmd.parse(args)
	f := parseFilters(*filterList)
	f.check("dangling", "reference", "label")
	if len(rest) > 0 {
		f["reference"] = append(f["reference"], rest[0])
	}

	imgs, err := image.List()
	if err != nil {
		fatal(err)
	}
	tags := loadTagIndex()
	users := map[string]int{}
	if list, err := container.List(); err == nil {
		for _, c := range list {
			users[c.Config.ImageID]++
		}
	}
	var rows [][]string
	var formatted []any
	count := 0
	for _, img := range imgs {
		if img.Intermediate && !*showAll {
			continue
		}
		names := tags[img.ID]
		if !imageMatch(img, names, f) {
			continue
		}
		count++
		id := image.ShortID(img.ID)
		if *noTrunc {
			id = img.ID
		}
		if *quiet {
			fmt.Println(id)
			continue
		}
		if *format != "" {
			if len(names) == 0 {
				names = []string{"<none>:<none>"}
			}
			for _, n := range names {
				formatted = append(formatted, newImageRow(img, n, id, users[img.ID]))
			}
			continue
		}
		if len(names) == 0 {
			names = []string{dimmed("untagged")}
		}
		used := ""
		if n := users[img.ID]; n > 0 {
			used = good(fmt.Sprintf("● %d %s", n, plural(n, "container", "containers")))
		}
		for _, t := range names {
			if img.Architecture != "" && img.Architecture != goruntime.GOARCH {
				t += " " + dimmed("linux/"+img.Architecture)
			}
			rows = append(rows, []string{t, dimmed(image.ShortID(img.ID)[:8]), progress.Human(img.Size), dimmed(built(img.Created)), used})
		}
	}
	if *format != "" {
		if *format == "json" {
			*format = "{{json .}}"
		}
		printFormatted(*format, formatted, imageHeaders)
		return
	}
	if *quiet {
		return
	}
	if count == 0 {
		fmt.Println(dimmed("  no images yet · kaiten pull IMAGE or kaiten build"))
		return
	}
	fmt.Println()
	table("  ", rows)
	logical, onDisk, _ := image.Usage()
	fmt.Println()
	line := fmt.Sprintf("  %d %s · %s unpacked · %s on disk", count, plural(count, "image", "images"), progress.Human(logical), progress.Human(onDisk))
	if logical > 0 && onDisk < logical {
		line += " · " + cool(fmt.Sprintf("%.0f%% saved by sharing chunks and compression", 100-100*float64(onDisk)/float64(logical)))
	}
	fmt.Println(dimmed(line))
}

func cmdTag(args []string) {
	names := newCommand("tag", "SOURCE TARGET").parse(args)
	if len(names) != 2 {
		fatalf("tag requires SOURCE and TARGET")
	}
	img, err := image.Get(names[0])
	if err != nil {
		fatal(err)
	}
	if err := image.Tag(names[1], img.ID); err != nil {
		fatal(err)
	}
}

func cmdRmi(args []string) {
	cmd := newCommand("rmi", "[OPTIONS] IMAGE [IMAGE...]")
	force := cmd.bool("f,force", "remove the image even if it has several tags")
	for _, name := range cmd.parse(args) {
		if err := removeImage(name, *force); err != nil {
			fatal(err)
		}
	}
	reclaim()
}

func removeImage(name string, force bool) error {
	img, err := image.Get(name)
	if err != nil {
		return err
	}

	tags := image.TagsOf(img.ID)
	if r, err := image.ParseRef(name); err == nil && len(tags) > 1 && !force {
		if _, err := image.Untag(r.Name()); err == nil {
			fmt.Println(dimmed("○"), "untagged", r.Name())
			return nil
		}
	}
	return container.WithLock(func() error {
		if users := containersUsing(img.ID); len(users) > 0 {
			return fmt.Errorf("image %s is used by container %s", name, users[0])
		}
		for _, t := range tags {
			image.Untag(t)
			fmt.Println(dimmed("○"), "untagged", t)
		}
		fmt.Println(good("●"), "removed image", image.ShortID(img.ID))
		err := image.Remove(img.ID)
		lazy.Cancel(img.ID)
		return err
	})
}

func containersUsing(id string) []string {
	list, _ := container.List()
	var out []string
	for _, c := range list {
		if c.Config.ImageID == id {
			out = append(out, c.Name)
		}
	}
	return out
}

func reclaim() {
	res, err := image.GC()
	if err != nil {
		fatal(err)
	}
	if res.Freed > 0 {
		fmt.Printf("%s freed %s · %d layers, %d chunks no longer shared by anything\n", good("●"), progress.Human(res.Freed), res.Layers, res.Chunks)
	}
}

func cmdImagePrune(args []string) {
	cmd := newCommand("image prune", "[OPTIONS]")
	all := cmd.bool("a,all", "remove all images without containers, not just untagged ones")
	p := newPruning(cmd.pruneFlags())
	cmd.parsePrune(args)
	p.addImages(*all)
	p.run()
}

func cmdLogin(args []string) {
	cmd := newCommand("login", "[OPTIONS] [SERVER]")
	user := cmd.string("u,username", "", "username")
	pass := cmd.string("p,password", "", "password or token")
	stdin := cmd.bool("password-stdin", "read the password from stdin")
	rest := cmd.parse(args)
	server := image.DockerHub
	if len(rest) > 0 {
		server = rest[0]
	}
	in := bufio.NewReader(os.Stdin)
	if *user == "" {
		fmt.Print("Username: ")
		line, _ := in.ReadString('\n')
		*user = strings.TrimSpace(line)
	}
	if *stdin || *pass == "" {
		if !*stdin {
			fmt.Print("Password: ")
		}
		line, _ := in.ReadString('\n')
		*pass = strings.TrimSpace(line)
	}
	where, err := registry.SaveCredentials(server, *user, *pass)
	if err != nil {
		fatal(err)
	}
	fmt.Println("Login credentials for", server, "saved in", where)
}

func cmdLogout(args []string) {
	rest := newCommand("logout", "[SERVER]").parse(args)
	server := image.DockerHub
	if len(rest) > 0 {
		server = rest[0]
	}
	if err := registry.RemoveCredentials(server); err != nil {
		fatal(err)
	}
}
