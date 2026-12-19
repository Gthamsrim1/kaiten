// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package nameserver

import (
	"bytes"
	"encoding/binary"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const hosts = "127.0.0.1\tlocalhost\n# kaiten network front\n10.90.0.2\tWeb www\n10.90.1.2\tweb\nfd00::2\tweb\nbad line\n10.90.0.3\tdb\n"

func ask(name string, kind uint16) []byte {
	msg := append([]byte{7, 9, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0}, encodeName(name)...)
	return append(binary.BigEndian.AppendUint16(msg, kind), 0, 1)
}

func testServer(upstream ...string) *server {
	return &server{port: "0", find: func(ip netip.Addr) (client, bool) {
		return client{hosts: hosts, upstream: upstream}, ip.String() == "10.90.0.2"
	}}
}

func TestAnswersFromHosts(t *testing.T) {
	s, from := testServer(), netip.MustParseAddr("10.90.0.2")
	for _, c := range []struct {
		name    string
		kind    uint16
		code    byte
		answers int
		has     []byte
	}{
		{"WEB", typeA, codeOK, 2, []byte{10, 90, 1, 2}},
		{"www", typeA, codeOK, 1, []byte{10, 90, 0, 2}},
		{"web", typeAAAA, codeOK, 1, netip.MustParseAddr("fd00::2").AsSlice()},
		{"db", typeAAAA, codeOK, 0, nil},
		{"db", 15, codeOK, 0, nil},
		{"3.0.90.10.in-addr.arpa", typePTR, codeOK, 1, encodeName("db")},
		{"9.0.90.10.in-addr.arpa", typePTR, codeNotFound, 0, nil},
		{"example.com", typeA, codeFailed, 0, nil},
	} {
		out := s.answer(ask(c.name, c.kind), from, "udp")
		if out[0] != 7 || out[1] != 9 || out[2] != 0x81 || out[3]&15 != c.code || int(out[7]) != c.answers || !bytes.HasSuffix(out, c.has) {
			t.Errorf("%s %d: % x", c.name, c.kind, out)
		}
	}
	if out := s.answer(ask("web", typeA), netip.MustParseAddr("10.90.0.9"), "udp"); out[3]&15 != codeRefused {
		t.Errorf("an unknown client got % x", out)
	}
	if out := s.answer(append(ask("web", typeA)[:14], 0xff), from, "udp"); out[3]&15 != codeFormat {
		t.Errorf("malformed query: % x", out)
	}
	if s.answer([]byte{1, 2, 0x80, 0, 0, 0, 0, 0, 0, 0, 0, 0}, from, "udp") != nil || s.answer([]byte{1}, from, "udp") != nil {
		t.Error("answered a response or a stub")
	}
}

func TestForwards(t *testing.T) {
	udp, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	go func() {
		buf := make([]byte, 512)
		for {
			n, from, err := udp.ReadFrom(buf)
			if err != nil {
				return
			}
			q, _ := parse(buf[:n])
			udp.WriteTo([]byte("xx stray packet to ignore"), from)
			udp.WriteTo(reply(buf[:n], q, codeOK, []byte{1, 2, 3, 4}), from)
		}
	}()
	_, port, _ := net.SplitHostPort(udp.LocalAddr().String())
	s := testServer("127.0.0.1")
	s.port = port
	if out := s.answer(ask("example.com", typeA), netip.MustParseAddr("10.90.0.2"), "udp"); !bytes.HasSuffix(out, []byte{1, 2, 3, 4}) {
		t.Errorf("forwarded answer: % x", out)
	}
}

func TestUpstream(t *testing.T) {
	f := filepath.Join(t.TempDir(), "resolv.conf")
	os.WriteFile(f, []byte("# x\nsearch lan\nnameserver 127.0.0.53\nnameserver 127.0.2.2\nnameserver 192.168.1.1\n"), 0o644)
	if got := Upstream(nil, f); !slices.Equal(got, []string{Forward, "192.168.1.1"}) {
		t.Errorf("host servers %v", got)
	}
	if got := Upstream([]string{"9.9.9.9"}, f); !slices.Equal(got, []string{"9.9.9.9"}) {
		t.Errorf("custom servers %v", got)
	}
	if got := Upstream(nil, "/no/such/file"); len(got) == 0 {
		t.Error("no fallback servers")
	}
}

func FuzzAnswer(f *testing.F) {
	f.Add(ask("web", typeA))
	f.Add(ask("3.0.90.10.in-addr.arpa", typePTR))
	f.Fuzz(func(t *testing.T, msg []byte) {
		if out := testServer().answer(msg, netip.MustParseAddr("10.90.0.2"), "udp"); out != nil && len(out) < 12 {
			t.Errorf("short answer % x", out)
		}
	})
}
