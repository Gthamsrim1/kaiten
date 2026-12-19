// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package container

import (
	"testing"
)

func TestParseMount(t *testing.T) {
	dir := t.TempDir()
	for spec, want := range map[string]Mount{
		"type=bind,source=" + dir + ",target=/d,readonly": {Type: "bind", Source: dir, Target: "/d", ReadOnly: true},
		"type=bind,src=" + dir + ",dst=/d,ro=false":       {Type: "bind", Source: dir, Target: "/d"},
		"source=data,target=/d":                           {Type: "volume", Source: "data", Target: "/d"},
		"type=tmpfs,destination=/d,tmpfs-size=2m":         {Type: "tmpfs", Target: "/d", Size: 2 << 20},
	} {
		if got, err := ParseMount(spec); err != nil || got != want {
			t.Errorf("%s: %+v %v", spec, got, err)
		}
	}
	for _, bad := range []string{"", "type=bind,target=/d", "type=bind,source=" + dir + "/missing,target=/d", "source=data", "source=data,target=rel",
		"source=../x,target=/d", "source=data,target=/d,tmpfs-size=1m", "type=tmpfs,target=/d,source=x", "type=npipe,source=x,target=/d",
		"source=data,target=/d,bind-propagation=shared", "source=data,target=/d,readonly=maybe"} {
		if got, err := ParseMount(bad); err == nil {
			t.Errorf("%q accepted: %+v", bad, got)
		}
	}
}

func TestCheckSysctls(t *testing.T) {
	for _, name := range []string{"net.core.somaxconn", "net.ipv4.ip_unprivileged_port_start", "kernel.shmmax", "fs.mqueue.msg_max"} {
		if err := CheckSysctls(map[string]string{name: "1"}, "pasta"); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, name := range []string{"vm.swappiness", "kernel.core_pattern", "net", "net..core", "net./../kernel.core_pattern", "fs.mqueue.../x", ""} {
		if CheckSysctls(map[string]string{name: "1"}, "pasta") == nil {
			t.Errorf("%q accepted", name)
		}
	}
	for _, network := range []string{"host", "container:x"} {
		if CheckSysctls(map[string]string{"net.core.somaxconn": "1"}, network) == nil {
			t.Errorf("a net sysctl was accepted with --network %s", network)
		}
	}
}
