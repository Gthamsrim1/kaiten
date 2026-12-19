// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package nameserver

import (
	"encoding/binary"
	"errors"
	"net/netip"
	"strconv"
	"strings"
)

const (
	typeA    = 1
	typePTR  = 12
	typeAAAA = 28

	codeOK       = 0
	codeFormat   = 1
	codeFailed   = 2
	codeNotFound = 3
	codeRefused  = 5

	ttl        = 5
	maxAnswers = 16
)

type query struct {
	name  string
	kind  uint16
	raw   []byte
	flags byte
}

func parse(msg []byte) (query, error) {
	bad := errors.New("malformed query")
	if len(msg) < 12 || msg[2]&0xf8 != 0 || binary.BigEndian.Uint16(msg[4:]) != 1 {
		return query{}, bad
	}
	var labels []string
	i, total := 12, 0
	for {
		if i >= len(msg) {
			return query{}, bad
		}
		n := int(msg[i])
		i++
		if n == 0 {
			break
		}
		if total += n + 1; n > 63 || total > 254 || i+n > len(msg) {
			return query{}, bad
		}
		labels = append(labels, string(msg[i:i+n]))
		i += n
	}
	if i+4 > len(msg) {
		return query{}, bad
	}
	return query{name: strings.ToLower(strings.Join(labels, ".")), kind: binary.BigEndian.Uint16(msg[i:]),
		raw: msg[12 : i+4], flags: msg[2] & 1}, nil
}

func reply(msg []byte, q query, code byte, answers ...[]byte) []byte {
	out := make([]byte, 12, 512)
	copy(out, msg[:2])
	out[2], out[3] = 0x80|q.flags, 0x80|code
	if q.raw != nil {
		out[5] = 1
	}
	out[7] = byte(len(answers))
	out = append(out, q.raw...)
	for _, data := range answers {
		out = append(out, 0xc0, 12)
		out = binary.BigEndian.AppendUint16(out, q.kind)
		out = append(out, 0, 1)
		out = binary.BigEndian.AppendUint32(out, ttl)
		out = binary.BigEndian.AppendUint16(out, uint16(len(data)))
		out = append(out, data...)
	}
	return out
}

func encodeName(name string) []byte {
	var out []byte
	for _, l := range strings.Split(name, ".") {
		if l == "" || len(l) > 63 {
			return nil
		}
		out = append(append(out, byte(len(l))), l...)
	}
	if len(out) > 254 {
		return nil
	}
	return append(out, 0)
}

func local(q query, hosts string) (answers [][]byte, known bool) {
	var reverse netip.Addr
	if octets, ok := strings.CutSuffix(q.name, ".in-addr.arpa"); ok && q.kind == typePTR {
		var b [4]byte
		parts := strings.Split(octets, ".")
		for i, p := range parts {
			if n, err := strconv.ParseUint(p, 10, 8); err == nil && len(parts) == 4 {
				b[3-i] = byte(n)
			}
		}
		reverse = netip.AddrFrom4(b)
		known = b[0] == 10 && b[1] == 90
	}
	for line := range strings.Lines(hosts) {
		f := strings.Fields(line)
		if len(f) < 2 || len(answers) == maxAnswers {
			continue
		}
		ip, err := netip.ParseAddr(f[0])
		if err != nil {
			continue
		}
		if ip == reverse && q.kind == typePTR {
			if n := encodeName(f[1]); n != nil {
				return [][]byte{n}, true
			}
		}
		for _, name := range f[1:] {
			if !strings.EqualFold(name, q.name) {
				continue
			}
			known = true
			if q.kind == typeA && ip.Is4() || q.kind == typeAAAA && ip.Is6() {
				answers = append(answers, ip.AsSlice())
			}
			break
		}
	}
	return answers, known
}
