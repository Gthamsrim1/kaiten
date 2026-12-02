// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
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
	rest := cmd.parse(args)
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
		r := &project.Recipe{Dockerfile: df, Context: ctx, Args: map[string]string{}}
		for _, a := range *buildArgs {
			k, v, _ := strings.Cut(a, "=")
			r.Args[k] = v
		}
		b := (&stack.Stack{File: &project.File{Dir: ".", Images: map[string]*project.Recipe{"image": r}}, Out: out}).Builder(*noCache)
		b.Tag = func(string) string { return *tag }
		if *tag == "" {
			b.Tag = nil
		}
		img, err := b.Build("image")
		if err != nil {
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
	for _, n := range names {
		img, err := b.Build(n)
		if err != nil {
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
	cmd.parse(args)

	s := loadStack(defaultFile(*file))
	if err := s.Up(*noCache); err != nil {
		fatal(err)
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
	fmt.Println(dimmed("  ⟳ following logs of " + strings.Join(names, ", ") + " · Ctrl-C stops them"))

	sigs := make(chan os.Signal, 2)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM)
	done := make(chan struct{})
	go func() { followAll(list); close(done) }()
	select {
	case <-sigs:
		fmt.Fprintln(os.Stderr, dimmed("\n  ⟳ stopping "+s.File.Name+" · press Ctrl-C again to kill"))
		go func() {
			<-sigs
			for _, c := range s.Containers() {
				runtime.Kill(c, syscall.SIGKILL)
			}
		}()
		s.Stop()
	case <-done:
	}
}

func cmdDown(args []string) {
	cmd := newCommand("down", "[OPTIONS]")
	file := cmd.string("f,file", "", "project file (default kaiten.yml)")
	volumes := cmd.bool("v,volumes", "also remove the project's named volumes")
	cmd.parse(args)
	if err := loadStack(defaultFile(*file)).Down(*volumes); err != nil {
		fatal(err)
	}
}

var logColors = []string{"\x1b[36m", "\x1b[33m", "\x1b[32m", "\x1b[35m", "\x1b[34m", "\x1b[91m"}

func followAll(list map[string]*container.Container) {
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
			f, err := os.Open(container.Dir(c.ID, "container.log"))
			if err != nil {
				return
			}
			defer f.Close()
			var pending []byte
			buf := make([]byte, 32<<10)
			for {
				n, _ := f.Read(buf)
				pending = append(pending, buf[:n]...)
				for {
					nl := bytes.IndexByte(pending, '\n')
					if nl < 0 {
						break
					}
					mu.Lock()
					fmt.Print(prefix + string(pending[:nl+1]))
					mu.Unlock()
					pending = pending[nl+1:]
				}
				if n > 0 {
					continue
				}
				if !container.Alive(c.State.ShimPid, c.ID) {
					mu.Lock()
					if len(pending) > 0 {
						fmt.Println(prefix + string(pending))
					}
					if done, err := container.Load(c.ID); err == nil {
						fmt.Println(dimmed(fmt.Sprintf("%-*s ○ exited with code %d", width, name, done.State.ExitCode)))
					}
					mu.Unlock()
					return
				}
				time.Sleep(200 * time.Millisecond)
			}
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
