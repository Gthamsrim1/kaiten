// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dockerapi

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/compat"
	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
	"golang.org/x/sys/unix"
)

const autoRemoveLabel = "kaiten.api.autoremove"

func (s *Server) containers(w http.ResponseWriter, r *http.Request, parts []string) {
	switch {
	case len(parts) == 1 && parts[0] == "json":
		s.list(w, r)
		return
	case len(parts) == 1 && parts[0] == "create" && r.Method == http.MethodPost:
		s.create(w, r)
		return
	case len(parts) == 0:
		fail(w, http.StatusNotFound, "no such endpoint")
		return
	}
	c, err := container.Find(parts[0])
	if code, ok := s.removedExit(parts[0]); err != nil && ok && len(parts) == 2 && parts[1] == "wait" {
		reply(w, http.StatusOK, map[string]any{"StatusCode": code})
		return
	}
	if err != nil {
		failErr(w, err)
		return
	}
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}
	switch {
	case action == "" && r.Method == http.MethodDelete:
		s.remove(w, r, c)
	case action == "json":
		reply(w, http.StatusOK, compat.Container(c))
	case action == "wait":
		s.wait(w, r, c)
	case action == "logs":
		s.logs(w, r, c)
	case action == "attach":
		s.attach(w, r, c)
	case action == "resize":
		w.WriteHeader(http.StatusOK)
	case action == "exec" && r.Method == http.MethodPost:
		s.execCreate(w, r, c)
	case r.Method == http.MethodPost:
		s.control(w, r, c, action)
	default:
		fail(w, http.StatusNotFound, "kaiten does not support "+r.Method+" "+r.URL.Path)
	}
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	var b createBody
	if !decode(w, r, &b) {
		return
	}
	if b.HostConfig.AutoRemove {
		b.HostConfig.AutoRemove = false
		if b.Labels == nil {
			b.Labels = map[string]string{}
		}
		b.Labels[autoRemoveLabel] = "true"
	}
	args, err := b.args()
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	c, err := s.Create(r.URL.Query().Get("name"), args)
	if err != nil {
		if strings.Contains(err.Error(), "no such image") {
			fail(w, http.StatusNotFound, "No such image: "+b.Image)
			return
		}
		failErr(w, err)
		return
	}
	reply(w, http.StatusCreated, map[string]any{"Id": c.ID, "Warnings": []string{}})
}

func (s *Server) control(w http.ResponseWriter, r *http.Request, c *container.Container, action string) {
	q := r.URL.Query()
	timeout := time.Duration(c.Config.StopTimeout) * time.Second
	if t, err := strconv.Atoi(q.Get("t")); err == nil {
		timeout = time.Duration(t) * time.Second
	}
	live := c.State.Status == container.Running || c.State.Status == container.Paused
	var err error
	switch action {
	case "start":
		if live {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		err = s.start(c)
	case "stop":
		if !live {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		err = runtime.Stop(c, timeout)
	case "restart":
		runtime.Stop(c, timeout)
		runtime.Wait(c, 10*time.Second)
		if c, err = container.Load(c.ID); err == nil {
			err = s.start(c)
		}
	case "kill":
		sig := q.Get("signal")
		if sig == "" {
			sig = "KILL"
		}
		err = runtime.Kill(c, runtime.ParseSignal(sig))
	case "pause":
		err = runtime.Pause(c)
	case "unpause":
		err = runtime.Unpause(c)
	case "rename":
		err = container.Rename(c.ID, q.Get("name"))
	default:
		fail(w, http.StatusNotFound, "kaiten does not support "+action)
		return
	}
	if err != nil {
		failErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) start(c *container.Container) error {
	if _, err := runtime.Start(c, false); err != nil {
		return err
	}
	if cur, err := container.Load(c.ID); err == nil && cur.State.ShimPid > 0 {
		go unix.Wait4(cur.State.ShimPid, nil, 0, nil)
	}
	if c.Config.Labels[autoRemoveLabel] == "true" {
		if c, err := container.Load(c.ID); err == nil {
			go s.removeWhenDone(c)
		}
	}
	return nil
}

func (s *Server) removeWhenDone(c *container.Container) {
	runtime.Wait(c, 0)
	if c, err := container.Load(c.ID); err == nil {
		s.mu.Lock()
		s.exits[c.ID] = c.State.ExitCode
		s.mu.Unlock()
		runtime.KillAll(c)
		runtime.Remove(container.Dir(c.ID))
	}
}

func (s *Server) remove(w http.ResponseWriter, r *http.Request, c *container.Container) {
	if st := c.State.Status; st == container.Running || st == container.Paused || st == container.Restarting {
		if !truthy(r, "force") {
			fail(w, http.StatusConflict, "container "+c.Name+" is running: stop it first or use force")
			return
		}
		runtime.Kill(c, 9)
		runtime.Wait(c, 10*time.Second)
	}
	runtime.KillAll(c)
	if err := runtime.Remove(container.Dir(c.ID)); err != nil {
		failErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) wait(w http.ResponseWriter, r *http.Request, c *container.Container) {
	cond, id := r.URL.Query().Get("condition"), c.ID
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	enc := json.NewEncoder(w)
	for {
		c, err := container.Load(id)
		if err != nil {
			s.mu.Lock()
			code, ok := s.exits[id]
			s.mu.Unlock()
			if ok {
				enc.Encode(map[string]any{"StatusCode": code})
			} else {
				enc.Encode(map[string]any{"StatusCode": -1, "Error": map[string]string{"Message": err.Error()}})
			}
			return
		}
		switch st := c.State.Status; {
		case st == container.Created && cond != "not-running":
		case st == container.Running || st == container.Paused || st == container.Restarting:
			runtime.Wait(c, time.Second)
		case cond == "removed" && c.Config.Labels[autoRemoveLabel] == "true":
		default:
			enc.Encode(map[string]any{"StatusCode": c.State.ExitCode})
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	list, err := container.List()
	if err != nil {
		failErr(w, err)
		return
	}
	slices.SortFunc(list, func(a, b *container.Container) int { return b.Created.Compare(a.Created) })
	out := []map[string]any{}
	for _, c := range list {
		live := c.State.Status == container.Running || c.State.Status == container.Paused
		if !live && !truthy(r, "all") {
			continue
		}
		ports := []map[string]any{}
		for _, p := range c.Config.Ports {
			ip := p.HostIP
			if ip == "" {
				ip = "0.0.0.0"
			}
			ports = append(ports, map[string]any{"IP": ip, "PrivatePort": p.ContainerPort, "PublicPort": p.HostPort, "Type": p.Proto})
		}
		out = append(out, map[string]any{
			"Id": c.ID, "Names": []string{"/" + c.Name}, "Image": c.Config.Image, "ImageID": c.Config.ImageID,
			"Command": strings.Join(c.Config.Cmd, " "), "Created": c.Created.Unix(), "State": string(c.State.Status),
			"Status": status(c), "Ports": ports, "Labels": c.Config.Labels,
			"HostConfig": map[string]string{"NetworkMode": c.Config.Network}, "Mounts": []any{},
		})
	}
	reply(w, http.StatusOK, out)
}

func status(c *container.Container) string {
	switch c.State.Status {
	case container.Running, container.Paused:
		if c.State.Health != nil {
			return "Up (" + c.State.Health.Status + ")"
		}
		return "Up"
	case container.Exited:
		return "Exited (" + strconv.Itoa(c.State.ExitCode) + ")"
	}
	return "Created"
}
