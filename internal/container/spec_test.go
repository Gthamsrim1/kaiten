// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package container

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParsePortsSpecs(t *testing.T) {
	got, err := ParsePorts([]string{"8080:80", "127.0.0.1:53:53/udp", "9000", "[::]:8080:80", "[::1]:53:53/udp"}, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []Port{
		{HostPort: 8080, ContainerPort: 80, Proto: "tcp"},
		{HostIP: "127.0.0.1", HostPort: 53, ContainerPort: 53, Proto: "udp"},
		{HostPort: 9000, ContainerPort: 9000, Proto: "tcp"},
		{HostIP: "::", HostPort: 8080, ContainerPort: 80, Proto: "tcp"},
		{HostIP: "::1", HostPort: 53, ContainerPort: 53, Proto: "udp"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
	all, _ := ParsePorts(nil, true, map[string]struct{}{"5432/tcp": {}})
	if len(all) != 1 || all[0].HostPort != 5432 || all[0].ContainerPort != 5432 {
		t.Errorf("-P: %+v", all)
	}
	for _, bad := range []string{"a:b", "1:2:3:4", "80:x", "[::]:80", "[::1:80:80"} {
		if _, err := ParsePorts([]string{bad}, false, nil); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestParseMountsSpecs(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	missing := filepath.Join(dir, "created")
	got, err := ParseMounts([]string{dir + ":/data:ro", "pgdata:/var/lib/pg", "~/x:/x", missing + ":/m"}, []string{"/run:size=1m"})
	if err != nil {
		t.Fatal(err)
	}
	want := []Mount{
		{Type: "bind", Source: dir, Target: "/data", ReadOnly: true},
		{Type: "volume", Source: "pgdata", Target: "/var/lib/pg"},
		{Type: "bind", Source: filepath.Join(dir, "x"), Target: "/x"},
		{Type: "bind", Source: missing, Target: "/m"},
		{Type: "tmpfs", Target: "/run"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
	if _, err := os.Stat(missing); err != nil {
		t.Error("missing bind source not created, as docker does")
	}
	if _, err := ParseMounts([]string{"nocolon"}, nil); err == nil {
		t.Error("invalid volume accepted")
	}
	for _, bad := range []string{"x/../../..:/data", "a/b:/data", "-x:/data", "x\\y:/data"} {
		if _, err := ParseMounts([]string{bad}, nil); err == nil {
			t.Errorf("named volume %q escapes the volume directory", bad)
		}
	}
}

func TestCheckVolumeName(t *testing.T) {
	for _, good := range []string{"pgdata", "shop_pgdata", "a", "v1.2-x"} {
		if err := CheckVolumeName(good); err != nil {
			t.Errorf("%q rejected: %v", good, err)
		}
	}
	for _, bad := range []string{"", ".", "..", "../x", "a/b", "a/../..", "/abs", "-x", "_x", "a\x00b", "a b"} {
		if err := CheckVolumeName(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestParseBytesSizes(t *testing.T) {
	for in, want := range map[string]int64{"": 0, "512m": 512 << 20, "1g": 1 << 30, "1.5G": 3 << 29, "100": 100, "2k": 2048, "10b": 10} {
		if got, err := ParseBytes(in); err != nil || got != want {
			t.Errorf("%q: got %d, %v", in, got, err)
		}
	}
	if _, err := ParseBytes("lots"); err == nil {
		t.Error("invalid size accepted")
	}
}

func TestMergeEnvFiles(t *testing.T) {
	t.Setenv("FROM_HOST", "yes")
	f := filepath.Join(t.TempDir(), "env")
	os.WriteFile(f, []byte("# comment\nFILE=1\nA=file\n\n"), 0o644)
	got, err := MergeEnv([]string{"PATH=/bin", "A=image"}, []string{f}, []string{"A=cli", "FROM_HOST", "UNSET_VAR"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"PATH=/bin", "A=cli", "FILE=1", "FROM_HOST=yes"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	if _, err := MergeEnv(nil, []string{"/no/such/file"}, nil); err == nil {
		t.Error("missing env file accepted")
	}
}
