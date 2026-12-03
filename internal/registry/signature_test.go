// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newKey(t *testing.T) (*ecdsa.PrivateKey, string) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	file := filepath.Join(t.TempDir(), "cosign.pub")
	os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), 0o644)
	return key, file
}

func sign(t *testing.T, f *fakeRegistry, key *ecdsa.PrivateKey, repo, signedDigest, forDigest string) {
	payload, _ := json.Marshal(map[string]any{"critical": map[string]any{
		"identity": map[string]string{"docker-reference": f.host() + "/" + repo},
		"image":    map[string]string{"docker-manifest-digest": signedDigest},
		"type":     "cosign container image signature"}})
	sum := sha256.Sum256(payload)
	sig, _ := ecdsa.SignASN1(rand.Reader, key, sum[:])
	p := f.addBlob(payload)
	cfg := f.addBlob([]byte("{}"))
	m, _ := json.Marshal(Manifest{SchemaVersion: 2, MediaType: MediaOCIManifest,
		Config: Descriptor{MediaType: MediaOCIConfig, Digest: cfg, Size: 2},
		Layers: []Descriptor{{MediaType: cosignPayload, Digest: p, Size: int64(len(payload)),
			Annotations: map[string]string{cosignSignature: base64.StdEncoding.EncodeToString(sig)}}}})
	f.addManifest(strings.Replace(forDigest, ":", "-", 1)+".sig", MediaOCIManifest, m)
}

func manifestDigest(f *fakeRegistry, tag string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return sha(f.manifests[tag])
}

func TestPullRequiresAValidSignature(t *testing.T) {
	setup(t)
	f := newFake(t, "")
	key, pub := newKey(t)
	other, _ := newKey(t)
	writeSources(t, `{"verify":{"`+f.host()+`/signed":"`+pub+`"}}`)

	publish(t, f, "public/app", "open", map[string]string{"a": "1"})
	if _, err := Pull(f.host()+"/public/app:open", io.Discard); err != nil {
		t.Fatalf("repository outside the policy: %v", err)
	}

	publish(t, f, "signed/app", "1", map[string]string{"a": "unsigned"})
	if _, err := Pull(f.host()+"/signed/app:1", io.Discard); !errors.Is(err, ErrUnsigned) {
		t.Fatalf("unsigned image pulled: %v", err)
	}

	publish(t, f, "signed/app", "2", map[string]string{"a": "wrong key"})
	d2 := manifestDigest(f, "2")
	sign(t, f, other, "signed/app", d2, d2)
	if _, err := Pull(f.host()+"/signed/app:2", io.Discard); !errors.Is(err, ErrUnsigned) {
		t.Fatalf("image signed with another key pulled: %v", err)
	}

	publish(t, f, "signed/app", "3", map[string]string{"a": "copied signature"})
	d3 := manifestDigest(f, "3")
	sign(t, f, key, "signed/app", d2, d3)
	if _, err := Pull(f.host()+"/signed/app:3", io.Discard); !errors.Is(err, ErrUnsigned) {
		t.Fatalf("signature of another image accepted: %v", err)
	}

	publish(t, f, "signed/app", "4", map[string]string{"a": "other repository"})
	d4 := manifestDigest(f, "4")
	sign(t, f, key, "signed/evil", d4, d4)
	if _, err := Pull(f.host()+"/signed/app:4", io.Discard); !errors.Is(err, ErrUnsigned) {
		t.Fatalf("signature for another repository accepted: %v", err)
	}

	publish(t, f, "signed/app", "5", map[string]string{"a": "good"})
	d5 := manifestDigest(f, "5")
	sign(t, f, key, "signed/app", d5, d5)
	if _, err := Pull(f.host()+"/signed/app:5", io.Discard); err != nil {
		t.Fatalf("validly signed image: %v", err)
	}
}
