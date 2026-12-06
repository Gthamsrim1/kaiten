// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lazy

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
)

const (
	FillCommand = "__fill"
	fillDelay   = time.Second
)

func itoa(n int) string { return strconv.Itoa(n) }

func Start(img *image.Image, name string) error {
	if len(image.PartialLayers(img)) == 0 {
		return nil
	}
	if s, ok := Lookup(img.ID); ok && s.Running() && alive(s.PID) {
		return nil
	}
	os.MkdirAll(home.Path("lazy"), 0o755)
	log, err := os.OpenFile(home.Path("lazy", "fill.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd := exec.Command("/proc/self/exe", FillCommand, img.ID, name)
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	s := Status{Image: name, ID: img.ID, PID: cmd.Process.Pid, State: "pulling", Started: time.Now()}
	s.save()
	return cmd.Process.Release()
}

func Main(id, name string) int {
	syscall.Setpriority(syscall.PRIO_PROCESS, 0, 10)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer stop()
	img, err := image.Get(id)
	if err != nil {
		return 1
	}
	s := Status{Image: name, ID: img.ID, PID: os.Getpid(), State: "pulling", Started: time.Now()}
	if prev, ok := Lookup(img.ID); ok {
		s.Started = prev.Started
	}
	s.save()
	select {
	case <-time.After(fillDelay):
	case <-ctx.Done():
	}
	err = fillImage(ctx, img, &s)
	s.State = "done"
	if err != nil {
		s.State, s.Error = "failed", err.Error()
		fmt.Fprintf(os.Stderr, "%s %s: %v\n", time.Now().Format(time.RFC3339), name, err)
	}
	s.save()
	if err != nil {
		return 1
	}
	return 0
}

func fillImage(ctx context.Context, img *image.Image, s *Status) error {
	var base int64
	for _, d := range image.PartialLayers(img) {
		if !image.Exists(img.ID) {
			return context.Canceled
		}
		var cur *Reader
		quit, exited := make(chan struct{}), make(chan struct{})
		err := FillLayer(ctx, d, false, func(r *Reader) {
			cur = r
			s.Total += r.Total
			s.save()
			go s.track(r, base, quit, exited)
		})
		close(quit)
		if cur != nil {
			<-exited
			base += cur.Done.Load()
		}
		if err != nil {
			return err
		}
	}
	if left := image.PartialLayers(img); len(left) > 0 && ctx.Err() == nil {
		return fmt.Errorf("%d layers are still being pulled by another process", len(left))
	}
	s.Done = s.Total
	return ctx.Err()
}

func (s *Status) track(r *Reader, base int64, quit, exited chan struct{}) {
	defer close(exited)
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			s.Done = base + r.Done.Load()
			s.save()
		case <-quit:
			return
		}
	}
}

func Cancel(id string) {
	s, ok := Lookup(id)
	if !ok || !s.Running() || !alive(s.PID) {
		return
	}
	syscall.Kill(s.PID, syscall.SIGTERM)
	for range 100 {
		if !alive(s.PID) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}
