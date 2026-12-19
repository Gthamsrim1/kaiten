// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package nameserver

import (
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"os"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/network"
)

const (
	maxQueries = 256
	maxStreams = 64
	maxHosts   = 1 << 20
	timeout    = 5 * time.Second
)

type client struct {
	hosts    string
	upstream []string
}

type server struct {
	find func(netip.Addr) (client, bool)
	port string
}

func Serve() error {
	udp, err := net.ListenPacket("udp4", ":53")
	if err != nil {
		return err
	}
	tcp, err := net.Listen("tcp4", ":53")
	if err != nil {
		udp.Close()
		return err
	}
	s := &server{find: findClient, port: "53"}
	go s.packets(udp)
	go s.streams(tcp)
	return nil
}

func findClient(ip netip.Addr) (client, bool) {
	c := network.Holder(ip)
	if c == nil {
		return client{}, false
	}
	f, err := os.Open(container.Dir(c.ID, "hosts"))
	if err != nil {
		return client{}, false
	}
	defer f.Close()
	hosts, _ := io.ReadAll(io.LimitReader(f, maxHosts))
	return client{hosts: string(hosts), upstream: Upstream(c.Config.DNS, "/etc/resolv.conf")}, true
}

func (s *server) packets(conn net.PacketConn) {
	slots := make(chan struct{}, maxQueries)
	for {
		buf := make([]byte, 4096)
		n, from, err := conn.ReadFrom(buf)
		if err != nil {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		select {
		case slots <- struct{}{}:
			go func() {
				defer func() { <-slots }()
				if out := s.answer(buf[:n], from.(*net.UDPAddr).AddrPort().Addr().Unmap(), "udp"); out != nil {
					conn.WriteTo(out, from)
				}
			}()
		default:
		}
	}
}

func (s *server) streams(ln net.Listener) {
	slots := make(chan struct{}, maxStreams)
	for {
		conn, err := ln.Accept()
		if err != nil {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		select {
		case slots <- struct{}{}:
			go func() {
				defer func() { <-slots }()
				defer conn.Close()
				from := conn.RemoteAddr().(*net.TCPAddr).AddrPort().Addr().Unmap()
				for {
					conn.SetDeadline(time.Now().Add(2 * timeout))
					msg, err := readStream(conn)
					if err != nil {
						return
					}
					out := s.answer(msg, from, "tcp")
					if out == nil || writeStream(conn, out) != nil {
						return
					}
				}
			}()
		default:
			conn.Close()
		}
	}
}

func (s *server) answer(msg []byte, from netip.Addr, proto string) []byte {
	if len(msg) < 12 || msg[2]&0x80 != 0 {
		return nil
	}
	q, err := parse(msg)
	if err != nil {
		return reply(msg, q, codeFormat)
	}
	c, ok := s.find(from)
	if !ok {
		return reply(msg, q, codeRefused)
	}
	answers, known := local(q, c.hosts)
	switch {
	case known && q.kind == typePTR && len(answers) == 0:
		return reply(msg, q, codeNotFound)
	case known:
		return reply(msg, q, codeOK, answers...)
	}
	for _, up := range c.upstream {
		if out, err := forward(msg, net.JoinHostPort(up, s.port), proto); err == nil {
			return out
		}
	}
	return reply(msg, q, codeFailed)
}

func forward(msg []byte, to, proto string) ([]byte, error) {
	conn, err := net.DialTimeout(proto, to, timeout)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(timeout))
	if proto == "tcp" {
		if err := writeStream(conn, msg); err != nil {
			return nil, err
		}
		return readStream(conn)
	}
	if _, err := conn.Write(msg); err != nil {
		return nil, err
	}
	buf := make([]byte, 1<<16)
	for {
		n, err := conn.Read(buf)
		if err != nil {
			return nil, err
		}
		if n >= 12 && buf[0] == msg[0] && buf[1] == msg[1] {
			return buf[:n], nil
		}
	}
}

func readStream(r io.Reader) ([]byte, error) {
	var size [2]byte
	if _, err := io.ReadFull(r, size[:]); err != nil {
		return nil, err
	}
	msg := make([]byte, binary.BigEndian.Uint16(size[:]))
	_, err := io.ReadFull(r, msg)
	return msg, err
}

func writeStream(w io.Writer, msg []byte) error {
	_, err := w.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(msg))), msg...))
	return err
}
