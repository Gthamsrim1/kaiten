// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/image"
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
	cmd := newCommand("images", "[OPTIONS]")
	quiet := cmd.bool("q,quiet", "only show image IDs")
	cmd.parse(args)

	imgs, err := image.List()
	if err != nil {
		fatal(err)
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 3, ' ', 0)
	if !*quiet {
		fmt.Fprintln(w, "REPOSITORY\tTAG\tIMAGE ID\tCREATED\tSIZE")
	}
	for _, img := range imgs {
		if img.Intermediate {
			continue
		}
		if *quiet {
			fmt.Println(image.ShortID(img.ID))
			continue
		}
		tags := image.TagsOf(img.ID)
		if len(tags) == 0 {
			tags = []string{"<none>:<none>"}
		}
		for _, t := range tags {
			i := strings.LastIndex(t, ":")
			fmt.Fprintf(w, "%s\t%s\t%s\t%s ago\t%s\n", t[:i], t[i+1:], image.ShortID(img.ID), since(img.Created), registry.HumanSize(img.Size))
		}
	}
	w.Flush()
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
			fmt.Println("Untagged:", r.Name())
			return nil
		}
	}
	if users := containersUsing(img.ID); len(users) > 0 {
		return fmt.Errorf("image %s is used by container %s", name, users[0])
	}
	for _, t := range tags {
		image.Untag(t)
		fmt.Println("Untagged:", t)
	}
	fmt.Println("Deleted:", img.ID)
	return image.Remove(img.ID)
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
		fmt.Printf("Reclaimed %s (%d layers, %d chunks)\n", registry.HumanSize(res.Freed), res.Layers, res.Chunks)
	}
}

func cmdImagePrune(args []string) {
	cmd := newCommand("image prune", "[OPTIONS]")
	all := cmd.bool("a,all", "remove all images without containers, not just untagged ones")
	cmd.parse(args)
	imgs, _ := image.List()
	for _, img := range imgs {
		if len(containersUsing(img.ID)) > 0 || (!*all && (len(image.TagsOf(img.ID)) > 0 || img.Intermediate)) {
			continue
		}
		removeImage(img.ID, true)
	}
	reclaim()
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
	if err := registry.SaveCredentials(server, *user, *pass); err != nil {
		fatal(err)
	}
	fmt.Println("Login credentials saved for", server)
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
