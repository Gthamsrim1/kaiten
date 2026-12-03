// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pgp

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"strings"
)

var errShort = errors.New("pgp: truncated data")

func dearmor(b []byte) ([]byte, error) {
	if !bytes.HasPrefix(bytes.TrimSpace(b), []byte("-----BEGIN PGP")) {
		return b, nil
	}
	var body strings.Builder
	s := bufio.NewScanner(bytes.NewReader(b))
	state := 0
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		switch {
		case state == 0 && strings.HasPrefix(line, "-----BEGIN PGP"):
			state = 1
		case state == 1 && line == "":
			state = 2
		case state == 1 && !strings.Contains(line, ": "):
			state = 2
			body.WriteString(line)
		case state == 2 && strings.HasPrefix(line, "-----END PGP"):
			return base64.StdEncoding.DecodeString(body.String())
		case state == 2 && !strings.HasPrefix(line, "="):
			body.WriteString(line)
		}
	}
	return nil, errors.New("pgp: unterminated armor")
}

func firstPacket(b []byte, want int) ([]byte, error) {
	for len(b) > 0 {
		tag, body, rest, err := readPacket(b)
		if err != nil {
			return nil, err
		}
		if tag == want {
			return body, nil
		}
		b = rest
	}
	return nil, errors.New("pgp: packet not found")
}

func readPacket(b []byte) (tag int, body, rest []byte, err error) {
	if len(b) < 2 || b[0]&0x80 == 0 {
		return 0, nil, nil, errors.New("pgp: not a packet")
	}
	var n, hdr int
	if b[0]&0x40 != 0 {
		tag = int(b[0] & 0x3f)
		switch l := int(b[1]); {
		case l < 192:
			n, hdr = l, 2
		case l < 224 && len(b) >= 3:
			n, hdr = (l-192)<<8+int(b[2])+192, 3
		case l == 255 && len(b) >= 6:
			n, hdr = int(binary.BigEndian.Uint32(b[2:6])), 6
		default:
			return 0, nil, nil, errors.New("pgp: unsupported packet length")
		}
	} else {
		tag = int(b[0]>>2) & 0x0f
		switch b[0] & 3 {
		case 0:
			n, hdr = int(b[1]), 2
		case 1:
			if len(b) < 3 {
				return 0, nil, nil, errShort
			}
			n, hdr = int(binary.BigEndian.Uint16(b[1:3])), 3
		case 2:
			if len(b) < 5 {
				return 0, nil, nil, errShort
			}
			n, hdr = int(binary.BigEndian.Uint32(b[1:5])), 5
		default:
			n, hdr = len(b)-1, 1
		}
	}
	if n < 0 || hdr+n > len(b) {
		return 0, nil, nil, errShort
	}
	return tag, b[hdr : hdr+n], b[hdr+n:], nil
}

func mpi(b []byte) (val, rest []byte, err error) {
	if len(b) < 2 {
		return nil, nil, errShort
	}
	n := (int(binary.BigEndian.Uint16(b)) + 7) / 8
	if len(b) < 2+n {
		return nil, nil, errShort
	}
	return b[2 : 2+n], b[2+n:], nil
}

func subpackets(b []byte, fn func(typ byte, data []byte)) error {
	for len(b) > 0 {
		var n, hdr int
		switch l := int(b[0]); {
		case l < 192:
			n, hdr = l, 1
		case l < 255 && len(b) >= 2:
			n, hdr = (l-192)<<8+int(b[1])+192, 2
		case l == 255 && len(b) >= 5:
			n, hdr = int(binary.BigEndian.Uint32(b[1:5])), 5
		default:
			return errShort
		}
		if n < 1 || hdr+n > len(b) {
			return errShort
		}
		fn(b[hdr]&0x7f, b[hdr+1:hdr+n])
		b = b[hdr+n:]
	}
	return nil
}
