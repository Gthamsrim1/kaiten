// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"

	"github.com/Gthamsrim1/kaiten/internal/build"
	"github.com/Gthamsrim1/kaiten/internal/console"
	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/logfile"
	"github.com/Gthamsrim1/kaiten/internal/platform"
	"github.com/Gthamsrim1/kaiten/internal/progress"
	"github.com/Gthamsrim1/kaiten/internal/project"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
	"github.com/Gthamsrim1/kaiten/internal/stack"
)

func loadStack(file string) *stack.Stack {
	f, err := project.Load(file)
	if err != nil {
		fatal(err)
	}
	for _, w := range f.Warnings {
		fmt.Fprintf(os.Stderr, "kaiten: %s: %s\n", filepath.Base(file), w)
	}
	return &stack.Stack{File: f, Out: os.Stderr}
}

func cmdBuild(args []string) {
	cmd := newCommand("build", "[OPTIONS] [IMAGE...] | -t NAME [-f Dockerfile] CONTEXT")
	file := cmd.string("f,file", "", "kaiten.yml (default) or a Dockerfile with -t")
	tag := cmd.string("t,tag", "", "build a Dockerfile and tag the result")
	noCache := cmd.bool("no-cache", "do not use cached run steps")
	buildArgs := cmd.list("build-arg", "set a Dockerfile ARG (KEY=VALUE)")
	quiet := cmd.bool("q,quiet", "suppress the build output and print the image ID")
	target := cmd.string("target", "", "build this stage of the Dockerfile")
	wanted := cmd.string("platform", "", "build for another platform, such as linux/arm64; RUN then needs QEMU")
	secrets := cmd.list("secret", "expose a secret to RUN --mount=type=secret: id=ID,src=FILE (or env=VAR)")
	ssh := cmd.list("ssh", "forward an SSH agent to RUN --mount=type=ssh: default or ID=SOCKET")
	rest := cmd.parse(args)
	if _, err := platform.Parse(*wanted); err != nil {
		fatal(err)
	}
	opts, cleanup, err := buildInputs(*secrets, *ssh)
	defer cleanup()
	if err != nil {
		cleanup()
		fatal(err)
	}
	var out io.Writer = os.Stderr
	if *quiet {
		out = io.Discard
	}

	if *tag != "" || (len(rest) == 1 && isDir(rest[0]) && *file != "kaiten.yml") {
		ctx := "."
		if len(rest) > 0 {
			ctx = rest[0]
		}
		df := *file
		if df == "" {
			df = filepath.Join(ctx, "Dockerfile")
		}
		r := &project.Recipe{Dockerfile: df, Context: ctx, Target: *target, Args: map[string]string{}}
		for _, a := range *buildArgs {
			k, v, _ := strings.Cut(a, "=")
			r.Args[k] = v
		}
		b := (&stack.Stack{File: &project.File{Dir: ".", Images: map[string]*project.Recipe{"image": r}}, Out: out}).Builder(*noCache)
		b.Platform, b.Secrets, b.SSH = *wanted, opts.Secrets, opts.SSH
		b.Tag = func(string) string { return *tag }
		if *tag == "" {
			b.Tag = nil
		}
		img, err := b.Build("image")
		if err != nil {
			cleanup()
			fatal(fmt.Errorf("build failed: %w", err))
		}
		if *quiet {
			fmt.Println(img.ID)
		}
		return
	}

	s := loadStack(defaultFile(*file))
	names := rest
	if len(names) == 0 {
		for n := range s.File.Images {
			names = append(names, n)
		}
		sort.Strings(names)
	}
	s.Out = out
	b := s.Builder(*noCache)
	b.Platform, b.Secrets, b.SSH = *wanted, opts.Secrets, opts.SSH
	for _, n := range names {
		img, err := b.Build(n)
		if err != nil {
			cleanup()
			fatal(fmt.Errorf("build failed: %w", err))
		}
		if *quiet {
			fmt.Println(img.ID)
		}
	}
}

func cmdUp(args []string) {
	cmd := newCommand("up", "[OPTIONS]")
	file := cmd.string("f,file", "", "project file (default kaiten.yml)")
	detach := cmd.bool("d,detach", "start services in the background")
	noCache := cmd.bool("no-cache", "rebuild images without cached run steps")
	orphans := cmd.bool("remove-orphans", "remove containers of services that are no longer in the project file")
	cmd.parse(args)

	s := loadStack(defaultFile(*file))
	s.RemoveOrphans = *orphans
	if err := s.Up(*noCache); err != nil {
		fatal(err)
	}
	for _, c := range s.Containers() {
		hintBoot(c.Config)
	}
	if *detach {
		return
	}

	list := s.Containers()
	var names []string
	for _, c := range list {
		names = append(names, c.Name)
	}
	sort.Strings(names)
	out, keys, hint := io.Writer(os.Stdout), (<-chan console.Event)(nil), ""
	if console.Enabled() {
		screen := console.NewScreen(s.File.Name, "w back · d detach (services keep running)")
		var stop func()
		out, hint = screen.Writer(os.Stdout), " · w pulls · d detach"
		keys, stop = console.Listen(screen)
		defer stop()
	}
	fmt.Fprintln(out, dimmed("  ⟳ following logs of "+strings.Join(names, ", ")+" · Ctrl-C stops them"+hint))

	sigs := make(chan os.Signal, 2)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	done := make(chan struct{})
	go func() { followAll(list, out); close(done) }()
	select {
	case <-keys:
		fmt.Fprintln(os.Stderr, dimmed("\n  ○ detached · "+s.File.Name+" keeps running · kaiten logs -f · kaiten down"))
	case <-done:
	case <-sigs:
		fmt.Fprintln(os.Stderr, dimmed("\n  ⟳ stopping "+s.File.Name+" · press Ctrl-C again to kill"))
		go func() {
			<-sigs
			for _, c := range s.Containers() {
				runtime.Kill(c, syscall.SIGKILL)
			}
		}()
		s.Stop()
	}
}

func cmdDown(args []string) {
	cmd := newCommand("down", "[OPTIONS]")
	file := cmd.string("f,file", "", "project file (default kaiten.yml)")
	volumes := cmd.bool("v,volumes", "also remove the project's named volumes")
	rmi := cmd.string("rmi", "", "also remove images: local (built by the project) or all")
	cmd.bool("remove-orphans", "accepted for compose compatibility; down always removes orphans")
	cmd.parse(args)
	if *rmi != "" && *rmi != "local" && *rmi != "all" {
		fatalf("--rmi must be local or all")
	}
	s := loadStack(defaultFile(*file))
	err := s.Down(*volumes)
	if *volumes {
		defer undoHint()
	}
	if *rmi != "" {
		for _, ref := range projectImages(s.File, *rmi == "all") {
			if imageExists(ref) {
				if rerr := removeImage(ref, false); rerr != nil {
					fmt.Fprintln(os.Stderr, "kaiten:", rerr)
				}
			}
		}
	}
	if err != nil {
		fatal(err)
	}
}

func imageExists(ref string) bool {
	_, err := image.Get(ref)
	return err == nil
}

func projectImages(f *project.File, all bool) []string {
	seen := map[string]bool{}
	var out []string
	add := func(ref string) {
		if !seen[ref] {
			seen[ref] = true
			out = append(out, ref)
		}
	}
	names := make([]string, 0, len(f.Services))
	for n := range f.Services {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		ref := f.Services[n].Image
		if f.Images[ref] != nil {
			add(f.ImageTag(ref))
		} else if all {
			add(ref)
		}
	}
	return out
}

var logColors = []string{"\x1b[36m", "\x1b[33m", "\x1b[32m", "\x1b[35m", "\x1b[34m", "\x1b[91m"}

func followAll(list map[string]*container.Container, out io.Writer) {
	names := make([]string, 0, len(list))
	width := 0
	for name := range list {
		names = append(names, name)
		width = max(width, len(name))
	}
	sort.Strings(names)
	_, tty := progress.IsTTY(os.Stdout)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i, name := range names {
		c := list[name]
		prefix := fmt.Sprintf("%-*s │ ", width, name)
		if tty {
			prefix = logColors[i%len(logColors)] + prefix + "\x1b[0m"
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			mid := false
			logfile.Read(container.Dir(c.ID, "container.log"), logfile.Options{Tail: -1, Follow: true,
				Done: func() bool { return !container.Alive(c.State.ShimPid, c.ID) }}, func(e logfile.Entry) error {
				mu.Lock()
				defer mu.Unlock()
				if !mid {
					fmt.Fprint(out, prefix)
				}
				out.Write(e.Line)
				if mid = e.Partial; !mid {
					fmt.Fprintln(out)
				}
				return nil
			})
			mu.Lock()
			if mid {
				fmt.Fprintln(out)
			}
			if done, err := container.Load(c.ID); err == nil {
				fmt.Fprintln(out, dimmed(fmt.Sprintf("%-*s ○ exited with code %d", width, name, done.State.ExitCode)))
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
}

func defaultFile(f string) string {
	if f != "" {
		return f
	}
	for _, name := range append([]string{"kaiten.yml", "kaiten.yaml"}, project.ComposeFiles...) {
		if _, err := os.Stat(name); err == nil {
			return name
		}
	}
	fatalf("no kaiten.yml or compose.yaml in the current directory (use -f)")
	return ""
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func buildInputs(secrets, ssh []string) (*build.Builder, func(), error) {
	b := &build.Builder{Secrets: map[string]string{}, SSH: map[string]string{}}
	var temps []string
	cleanup := func() {
		for _, t := range temps {
			os.Remove(t)
		}
	}
	for _, s := range secrets {
		opts := map[string]string{}
		for _, kv := range strings.Split(s, ",") {
			k, v, _ := strings.Cut(kv, "=")
			opts[k] = v
		}
		id, src := opts["id"], opts["src"]+opts["source"]
		if env := opts["env"]; env != "" {
			os.MkdirAll(home.Path("tmp"), 0o700)
			f, err := os.CreateTemp(home.Path("tmp"), "secret-")
			if err != nil {
				return nil, cleanup, err
			}
			temps = append(temps, f.Name())
			f.WriteString(os.Getenv(env))
			f.Close()
			src = f.Name()
			if id == "" {
				id = env
			}
		}
		if id == "" || src == "" {
			return nil, cleanup, fmt.Errorf("--secret %q: want id=ID,src=FILE or id=ID,env=VAR", s)
		}
		abs, err := filepath.Abs(src)
		if err != nil {
			return nil, cleanup, err
		}
		b.Secrets[id] = abs
	}
	for _, s := range ssh {
		id, sock, ok := strings.Cut(s, "=")
		if !ok {
			sock = os.Getenv("SSH_AUTH_SOCK")
		}
		if sock == "" {
			return nil, cleanup, fmt.Errorf("--ssh %s: no agent socket (SSH_AUTH_SOCK is not set)", s)
		}
		b.SSH[id] = sock
	}
	return b, cleanup, nil
}
