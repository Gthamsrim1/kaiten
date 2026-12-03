// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dockerapi

import (
	"bufio"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/logfile"
)

type muxWriter struct {
	mu     *sync.Mutex
	w      io.Writer
	stream byte
	raw    bool
	flush  func()
}

func (m muxWriter) Write(p []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.raw {
		hdr := [8]byte{m.stream}
		binary.BigEndian.PutUint32(hdr[4:], uint32(len(p)))
		if _, err := m.w.Write(hdr[:]); err != nil {
			return 0, err
		}
	}
	n, err := m.w.Write(p)
	m.flush()
	return n, err
}

func streamType(raw bool) string {
	if raw {
		return "application/vnd.docker.raw-stream"
	}
	return "application/vnd.docker.multiplexed-stream"
}

func writers(w io.Writer, raw bool, flush func()) (stdout, stderr io.Writer) {
	mu := &sync.Mutex{}
	return muxWriter{mu, w, 1, raw, flush}, muxWriter{mu, w, 2, raw, flush}
}

func hijack(w http.ResponseWriter, r *http.Request, raw bool) (net.Conn, *bufio.ReadWriter, bool) {
	hj, ok := w.(http.Hijacker)
	if !ok {
		fail(w, http.StatusInternalServerError, "cannot hijack the connection")
		return nil, nil, false
	}
	conn, rw, err := hj.Hijack()
	if err != nil {
		return nil, nil, false
	}
	if r.Header.Get("Upgrade") != "" {
		rw.WriteString("HTTP/1.1 101 UPGRADED\r\nContent-Type: " + streamType(raw) + "\r\nConnection: Upgrade\r\nUpgrade: tcp\r\n\r\n")
	} else {
		rw.WriteString("HTTP/1.1 200 OK\r\nContent-Type: " + streamType(raw) + "\r\n\r\n")
	}
	rw.Flush()
	return conn, rw, true
}

func pipeLogs(id string, o logfile.Options, stdout, stderr io.Writer, wantOut, wantErr bool) error {
	o.Done = func() bool {
		cur, err := container.Load(id)
		if err != nil {
			return true
		}
		switch cur.State.Status {
		case container.Created, container.Running, container.Paused, container.Restarting:
			return false
		}
		return true
	}
	return logfile.Read(container.Dir(id, "container.log"), o, func(e logfile.Entry) error {
		var w io.Writer
		switch {
		case e.Stream == "stderr" && wantErr:
			w = stderr
		case e.Stream == "stdout" && wantOut:
			w = stdout
		default:
			return nil
		}
		line := e.Line
		if !e.Partial {
			line = append(line, '\n')
		}
		_, err := w.Write(line)
		return err
	})
}

func (s *Server) logs(w http.ResponseWriter, r *http.Request, c *container.Container) {
	q := r.URL.Query()
	o := logfile.Options{Tail: -1, Follow: truthy(r, "follow")}
	if n, err := strconv.Atoi(q.Get("tail")); err == nil {
		o.Tail = n
	}
	if n, err := strconv.ParseInt(q.Get("since"), 10, 64); err == nil && n > 0 {
		o.Since = time.Unix(n, 0)
	}
	if n, err := strconv.ParseInt(q.Get("until"), 10, 64); err == nil && n > 0 {
		o.Until = time.Unix(n, 0)
	}
	w.Header().Set("Content-Type", streamType(c.Config.Tty))
	w.WriteHeader(http.StatusOK)
	flush := func() {}
	if f, ok := w.(http.Flusher); ok {
		flush = f.Flush
	}
	stdout, stderr := writers(w, c.Config.Tty, flush)
	pipeLogs(c.ID, o, stdout, stderr, truthy(r, "stdout"), truthy(r, "stderr"))
}

func (s *Server) attach(w http.ResponseWriter, r *http.Request, c *container.Container) {
	conn, rw, ok := hijack(w, r, c.Config.Tty)
	if !ok {
		return
	}
	defer conn.Close()
	o := logfile.Options{Tail: 0, Follow: truthy(r, "stream")}
	if c.State.Status == container.Created || truthy(r, "logs") {
		o.Tail = -1
	}
	stdout, stderr := writers(rw, c.Config.Tty, func() { rw.Flush() })
	pipeLogs(c.ID, o, stdout, stderr, truthy(r, "stdout"), truthy(r, "stderr"))
	rw.Flush()
}
