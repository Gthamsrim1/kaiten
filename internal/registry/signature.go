// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/image"
)

const (
	cosignSignature = "dev.cosignproject.cosign/signature"
	cosignPayload   = "application/vnd.dev.cosign.simplesigning.v1+json"
)

var ErrUnsigned = errors.New("no valid signature")

type simpleSigning struct {
	Critical struct {
		Identity struct {
			Reference string `json:"docker-reference"`
		} `json:"identity"`
		Image struct {
			Digest string `json:"docker-manifest-digest"`
		} `json:"image"`
		Type string `json:"type"`
	} `json:"critical"`
}

func requiredKey(ref image.Ref) string {
	best, key := -1, ""
	repo := ref.Registry + "/" + ref.Repo
	cfg, _ := readSources()
	for scope, k := range cfg.Verify {
		scope = strings.TrimSuffix(scope, "/")
		if (repo == scope || strings.HasPrefix(repo, scope+"/") || ref.Repository() == scope ||
			strings.HasPrefix(ref.Repository(), scope+"/")) && len(scope) > best {
			best, key = len(scope), k
		}
	}
	return key
}

func (c *Client) verify(keyFile string, digests ...string) error {
	pub, err := readPublicKey(keyFile)
	if err != nil {
		return err
	}
	var reasons []string
	for _, d := range digests {
		err := c.verifyDigest(pub, d)
		if err == nil {
			return nil
		}
		reasons = append(reasons, err.Error())
	}
	return fmt.Errorf("%s: %w for %s (%s)", c.ref, ErrUnsigned, keyFile, strings.Join(reasons, "; "))
}

func (c *Client) verifyDigest(pub crypto.PublicKey, digest string) error {
	m, _, err := c.manifest(strings.Replace(digest, ":", "-", 1) + ".sig")
	if err != nil {
		return fmt.Errorf("no signature for %s", image.ShortID(digest))
	}
	for _, l := range m.Layers {
		sig, err := base64.StdEncoding.DecodeString(l.Annotations[cosignSignature])
		if l.MediaType != cosignPayload || err != nil || len(sig) == 0 {
			continue
		}
		payload, err := c.readBlob(l)
		if err != nil || !checkSignature(pub, payload, sig) {
			continue
		}
		var s simpleSigning
		if json.Unmarshal(payload, &s) == nil && s.Critical.Image.Digest == digest && c.sameRepo(s.Critical.Identity.Reference) {
			return nil
		}
	}
	return fmt.Errorf("signatures of %s do not match the key", image.ShortID(digest))
}

func (c *Client) sameRepo(signed string) bool {
	r, err := image.ParseRef(signed)
	return err == nil && r.Registry == c.ref.Registry && r.Repo == c.ref.Repo
}

func checkSignature(pub crypto.PublicKey, payload, sig []byte) bool {
	sum := sha256.Sum256(payload)
	switch k := pub.(type) {
	case *ecdsa.PublicKey:
		return ecdsa.VerifyASN1(k, sum[:], sig)
	case ed25519.PublicKey:
		return ed25519.Verify(k, payload, sig)
	case *rsa.PublicKey:
		return rsa.VerifyPKCS1v15(k, crypto.SHA256, sum[:], sig) == nil || rsa.VerifyPSS(k, crypto.SHA256, sum[:], sig, nil) == nil
	}
	return false
}

func readPublicKey(file string) (crypto.PublicKey, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("signature key: %w", err)
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf("signature key %s: not a PEM public key", file)
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("signature key %s: %w", file, err)
	}
	return pub, nil
}
