// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pgp

import (
	"bytes"
	"crypto"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"math/big"
)

type key struct {
	pub         *rsa.PublicKey
	fingerprint []byte
}

func parseKey(armored []byte) (*key, error) {
	raw, err := dearmor(armored)
	if err != nil {
		return nil, err
	}
	body, err := firstPacket(raw, 6)
	if err != nil {
		return nil, err
	}
	if len(body) < 6 || body[0] != 4 || body[5] != 1 {
		return nil, errors.New("pgp: only version 4 RSA keys are supported")
	}
	n, rest, err := mpi(body[6:])
	if err != nil {
		return nil, err
	}
	e, _, err := mpi(rest)
	if err != nil || len(e) > 4 {
		return nil, errors.New("pgp: bad RSA exponent")
	}
	h := sha1.New()
	h.Write([]byte{0x99, byte(len(body) >> 8), byte(len(body))})
	h.Write(body)
	return &key{pub: &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}, fingerprint: h.Sum(nil)}, nil
}

func Verify(armoredKey, data, armoredSig []byte) error {
	k, err := parseKey(armoredKey)
	if err != nil {
		return err
	}
	raw, err := dearmor(armoredSig)
	if err != nil {
		return err
	}
	body, err := firstPacket(raw, 2)
	if err != nil {
		return err
	}
	if len(body) < 6 || body[0] != 4 || body[1] != 0 || body[2] != 1 {
		return errors.New("pgp: only version 4 binary RSA signatures are supported")
	}
	h, alg, err := hasher(body[3])
	if err != nil {
		return err
	}
	hl := int(binary.BigEndian.Uint16(body[4:6]))
	if len(body) < 8+hl {
		return errShort
	}
	hashed := body[:6+hl]
	ul := int(binary.BigEndian.Uint16(body[6+hl:]))
	if len(body) < 10+hl+ul {
		return errShort
	}
	unhashed := body[8+hl : 8+hl+ul]
	left := body[8+hl+ul : 10+hl+ul]
	sig, _, err := mpi(body[10+hl+ul:])
	if err != nil {
		return err
	}
	if !issuedBy(k, hashed[6:], unhashed) {
		return errors.New("pgp: signature was not made by the release key")
	}

	h.Write(data)
	h.Write(hashed)
	h.Write([]byte{4, 0xff})
	h.Write(binary.BigEndian.AppendUint32(nil, uint32(len(hashed))))
	digest := h.Sum(nil)
	if !bytes.Equal(digest[:2], left) {
		return errors.New("pgp: signature does not match the data")
	}
	size := k.pub.Size()
	if len(sig) > size {
		return errors.New("pgp: signature too long")
	}
	padded := append(make([]byte, size-len(sig)), sig...)
	if err := rsa.VerifyPKCS1v15(k.pub, alg, digest, padded); err != nil {
		return errors.New("pgp: signature does not match the data")
	}
	return nil
}

func hasher(id byte) (hash.Hash, crypto.Hash, error) {
	switch id {
	case 8:
		return sha256.New(), crypto.SHA256, nil
	case 9:
		return sha512.New384(), crypto.SHA384, nil
	case 10:
		return sha512.New(), crypto.SHA512, nil
	}
	return nil, 0, fmt.Errorf("pgp: unsupported hash algorithm %d", id)
}

func issuedBy(k *key, hashed, unhashed []byte) bool {
	found := false
	check := func(typ byte, d []byte) {
		switch {
		case typ == 33 && len(d) == 21 && d[0] == 4:
			found = found || bytes.Equal(d[1:], k.fingerprint)
		case typ == 16 && len(d) == 8:
			found = found || bytes.Equal(d, k.fingerprint[12:])
		}
	}
	if subpackets(hashed, check) != nil || subpackets(unhashed, check) != nil {
		return false
	}
	return found
}
