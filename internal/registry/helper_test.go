// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package registry

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

const fakeHelper = `#!/bin/sh
store="$(dirname "$0")/store"
case "$1" in
get) read -r server; [ -f "$store" ] && grep -q "\"ServerURL\":\"$server\"" "$store" && cat "$store" || { echo "credentials not found"; exit 1; } ;;
store) cat > "$store" ;;
erase) rm -f "$store" ;;
esac
`

func withHelper(t *testing.T, config string) {
	t.Helper()
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "docker-credential-fake"), []byte(fakeHelper), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir := filepath.Join(os.Getenv("HOME"), ".docker")
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "config.json"), []byte(config), 0o600)
}

func TestCredentialHelperStore(t *testing.T) {
	setup(t)
	withHelper(t, `{"credsStore":"fake"}`)
	f := newFake(t, "basic")
	publish(t, f, "private", "1", map[string]string{"a": "b"})
	where, err := SaveCredentials(f.host(), "u", "p")
	if err != nil {
		t.Fatal(err)
	}
	if where != "docker-credential-fake" {
		t.Errorf("saved in %s", where)
	}
	if _, err := os.Stat(authPath()); err == nil {
		t.Error("password was also written to kaiten's auth.json")
	}
	if u, p := Credentials(f.host()); u != "u" || p != "p" {
		t.Errorf("helper credentials %q %q", u, p)
	}
	if _, err := Pull(f.host()+"/private:1", io.Discard); err != nil {
		t.Errorf("pull with helper credentials: %v", err)
	}
	RemoveCredentials(f.host())
	if u, _ := Credentials(f.host()); u != "" {
		t.Error("logout kept helper credentials")
	}
}

func TestCredHelpersPerRegistry(t *testing.T) {
	setup(t)
	f := newFake(t, "basic")
	withHelper(t, `{"credHelpers":{"`+f.host()+`":"fake"}}`)
	runHelper("fake", "store", []byte(`{"ServerURL":"`+f.host()+`","Username":"u","Secret":"p"}`))
	if u, p := Credentials(f.host()); u != "u" || p != "p" {
		t.Errorf("credHelpers lookup %q %q", u, p)
	}
	if u, _ := Credentials("other.example"); u != "" {
		t.Error("helper used for a registry it is not configured for")
	}
}
