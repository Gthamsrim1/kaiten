// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package allownet

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	goruntime "runtime"
	"sync"
	"syscall"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/pid1"
	"golang.org/x/sys/unix"
)

const maxConns = 256

type Relay struct {
	log       func(string)
	ctx       context.Context
	cancel    context.CancelFunc
	listeners []net.Listener
	slots     chan struct{}
	logged    sync.Map
}

func Start(pid int, allowed []string, log func(string)) (*Relay, error) {
	r := &Relay{log: log, slots: make(chan struct{}, maxConns)}
	r.ctx, r.cancel = context.WithCancel(context.Background())
	ready := make(chan error)
	go func() {
		goruntime.LockOSThread()
		ready <- r.listen(pid, allowed)
	}()
	if err := <-ready; err != nil {
		r.Close()
		return nil, fmt.Errorf("--allow-net: %w", err)
	}
	return r, nil
}

func (r *Relay) listen(pid int, allowed []string) error {
	ns, err := unix.Open(fmt.Sprintf("/proc/%d/ns/net", pid), unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(ns)
	if err := unix.Setns(ns, unix.CLONE_NEWNET); err != nil {
		return fmt.Errorf("enter the container's network: %w", err)
	}
	if err := pid1.LoopbackUp(); err != nil {
		return err
	}
	for _, h := range Hosts(allowed) {
		for _, port := range h.Ports {
			ln, err := net.Listen("tcp4", net.JoinHostPort(h.IP, port))
			if err != nil {
				return err
			}
			r.listeners = append(r.listeners, ln)
			go r.serve(ln, net.JoinHostPort(h.Name, port))
		}
	}
	return nil
}

func (r *Relay) serve(ln net.Listener, target string) {
	for {
		conn, err := ln.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		select {
		case r.slots <- struct{}{}:
			go func() {
				defer func() { <-r.slots }()
				r.forward(conn, target)
			}()
		default:
			conn.Close()
		}
	}
}

func (r *Relay) forward(in net.Conn, target string) {
	defer in.Close()
	d := net.Dialer{Timeout: 30 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		a, err := netip.ParseAddrPort(address)
		if err != nil || !public(a.Addr()) {
			return fmt.Errorf("%s is this computer or a private network", address)
		}
		return nil
	}}
	out, err := d.DialContext(r.ctx, "tcp", target)
	if err != nil {
		if _, seen := r.logged.LoadOrStore(target, true); !seen && r.ctx.Err() == nil {
			r.log("allow-net " + target + ": " + err.Error())
		}
		return
	}
	defer out.Close()
	stop := context.AfterFunc(r.ctx, func() {
		in.Close()
		out.Close()
	})
	defer stop()
	var wg sync.WaitGroup
	pipe := func(dst, src net.Conn) {
		if _, err := io.Copy(dst, src); err != nil {
			dst.Close()
			src.Close()
			return
		}
		dst.(*net.TCPConn).CloseWrite()
	}
	wg.Go(func() { pipe(out, in) })
	pipe(in, out)
	wg.Wait()
}

func (r *Relay) Close() {
	r.cancel()
	for _, ln := range r.listeners {
		ln.Close()
	}
}
