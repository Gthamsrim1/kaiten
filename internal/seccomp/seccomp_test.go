// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build amd64

package seccomp

import (
	"encoding/binary"
	"testing"

	"golang.org/x/sys/unix"
)

func run(t *testing.T, prog []unix.SockFilter, arch, nr uint32, args ...uint64) uint32 {
	data := make([]byte, 64)
	binary.LittleEndian.PutUint32(data[offNr:], nr)
	binary.LittleEndian.PutUint32(data[offArch:], arch)
	for i, a := range args {
		binary.LittleEndian.PutUint64(data[offArgs+8*i:], a)
	}
	var acc uint32
	for pc := 0; pc < len(prog); pc++ {
		in := prog[pc]
		switch in.Code {
		case unix.BPF_LD | unix.BPF_W | unix.BPF_ABS:
			acc = binary.LittleEndian.Uint32(data[in.K:])
		case unix.BPF_ALU | unix.BPF_AND | unix.BPF_K:
			acc &= in.K
		case unix.BPF_JMP | unix.BPF_JA:
			pc += int(in.K)
		case unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K, unix.BPF_JMP | unix.BPF_JGT | unix.BPF_K, unix.BPF_JMP | unix.BPF_JGE | unix.BPF_K:
			ok := map[uint16]bool{unix.BPF_JEQ: acc == in.K, unix.BPF_JGT: acc > in.K, unix.BPF_JGE: acc >= in.K}[in.Code&0xf0]
			if ok {
				pc += int(in.Jt)
			} else {
				pc += int(in.Jf)
			}
		case unix.BPF_RET | unix.BPF_K:
			return in.K
		default:
			t.Fatalf("pc %d: unexpected opcode %#x", pc, in.Code)
		}
	}
	t.Fatal("filter fell off the end")
	return 0
}

const (
	x86_64 = 0xc000003e
	i386   = 0x40000003
	allow  = unix.SECCOMP_RET_ALLOW
	eperm  = unix.SECCOMP_RET_ERRNO | uint32(unix.EPERM)
)

var dockerCaps = map[string]bool{"CHOWN": true, "DAC_OVERRIDE": true, "FSETID": true, "FOWNER": true,
	"MKNOD": true, "NET_RAW": true, "SETGID": true, "SETUID": true, "SETFCAP": true, "SETPCAP": true,
	"NET_BIND_SERVICE": true, "SYS_CHROOT": true, "KILL": true, "AUDIT_WRITE": true}

func compile(t *testing.T, caps map[string]bool) []unix.SockFilter {
	p, err := Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	prog, err := p.Compile(caps)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d instructions", len(prog))
	return prog
}

func TestDefaultProfile(t *testing.T) {
	prog := compile(t, dockerCaps)
	nr := func(name string) uint32 { return arches[0].nums[name] }
	cases := []struct {
		name string
		arch uint32
		nr   uint32
		args []uint64
		want uint32
	}{
		{"read", x86_64, nr("read"), nil, allow},
		{"execve", x86_64, nr("execve"), nil, allow},
		{"mount without SYS_ADMIN", x86_64, nr("mount"), nil, eperm},
		{"unshare without SYS_ADMIN", x86_64, nr("unshare"), nil, eperm},
		{"keyctl", x86_64, nr("keyctl"), nil, eperm},
		{"fork-style clone", x86_64, nr("clone"), []uint64{0x11}, allow},
		{"thread clone", x86_64, nr("clone"), []uint64{0x3d0f00}, allow},
		{"clone with CLONE_NEWNS", x86_64, nr("clone"), []uint64{0x20000}, eperm},
		{"clone with CLONE_NEWUSER", x86_64, nr("clone"), []uint64{0x10000000}, eperm},
		{"clone3 falls back", x86_64, nr("clone3"), nil, enosys},
		{"socket AF_UNIX", x86_64, nr("socket"), []uint64{1}, allow},
		{"socket AF_INET6", x86_64, nr("socket"), []uint64{10}, allow},
		{"socket AF_VSOCK", x86_64, nr("socket"), []uint64{40}, eperm},
		{"socket with high bits", x86_64, nr("socket"), []uint64{1 << 32}, eperm},
		{"personality query", x86_64, nr("personality"), []uint64{0xffffffff}, allow},
		{"personality other", x86_64, nr("personality"), []uint64{4}, eperm},
		{"newest known syscall", x86_64, nr("fchmodat2"), nil, allow},
		{"unknown future syscall", x86_64, 600, nil, enosys},
		{"gap in the table", x86_64, 400, nil, enosys},
		{"x32 ABI", x86_64, 0x40000000, nil, enosys},
		{"i386 chown32", i386, arches[1].nums["chown32"], nil, allow},
		{"i386 mount", i386, arches[1].nums["mount"], nil, eperm},
		{"unknown architecture", 0x12345, 0, nil, unix.SECCOMP_RET_KILL_PROCESS},
	}
	for _, c := range cases {
		if got := run(t, prog, c.arch, c.nr, c.args...); got != c.want {
			t.Errorf("%s: got %#x, want %#x", c.name, got, c.want)
		}
	}
}

func TestCapabilitiesWidenProfile(t *testing.T) {
	caps := map[string]bool{"SYS_ADMIN": true, "SYS_PTRACE": true}
	prog := compile(t, caps)
	nr := func(name string) uint32 { return arches[0].nums[name] }
	for _, name := range []string{"mount", "unshare", "setns", "ptrace", "clone3"} {
		if got := run(t, prog, x86_64, nr(name)); got != allow {
			t.Errorf("%s with SYS_ADMIN: got %#x", name, got)
		}
	}
	if got := run(t, prog, x86_64, nr("clone"), 0x20000); got != allow {
		t.Errorf("clone with CLONE_NEWNS and SYS_ADMIN: got %#x", got)
	}
	if got := run(t, prog, x86_64, nr("reboot")); got != eperm {
		t.Errorf("reboot without SYS_BOOT: got %#x", got)
	}
}

func TestEveryTableEntryIsReachable(t *testing.T) {
	prog := compile(t, dockerCaps)
	for i, a := range arches {
		audit := []uint32{x86_64, i386}[i]
		for name, nr := range a.nums {
			if got := run(t, prog, audit, nr, 0x11); got == enosys && name != "clone3" {
				t.Errorf("%s %s (%d) fell through to ENOSYS", a.name, name, nr)
			}
		}
	}
}

func TestOperators(t *testing.T) {
	p := &Profile{DefaultAction: "SCMP_ACT_ERRNO", Syscalls: []Rule{
		{Names: []string{"read"}, Action: "SCMP_ACT_ALLOW", Args: []Arg{{Index: 1, Value: 1<<32 + 5, Op: "SCMP_CMP_GE"}}},
		{Names: []string{"write"}, Action: "SCMP_ACT_ALLOW", Args: []Arg{{Index: 0, Value: 10, Op: "SCMP_CMP_LE"}, {Index: 2, Value: 3, Op: "SCMP_CMP_NE"}}},
		{Names: []string{"close"}, Action: "SCMP_ACT_ALLOW", Args: []Arg{{Index: 0, Value: 0xf0, ValueTwo: 0x30, Op: "SCMP_CMP_MASKED_EQ"}}},
		{Names: []string{"open"}, Action: "SCMP_ACT_ALLOW", Args: []Arg{{Index: 0, Value: 7, Op: "SCMP_CMP_GT"}}},
	}}
	prog, err := p.Compile(nil)
	if err != nil {
		t.Fatal(err)
	}
	nr := func(name string) uint32 { return arches[0].nums[name] }
	for _, c := range []struct {
		name string
		args []uint64
		want uint32
	}{
		{"read", []uint64{0, 1<<32 + 5}, allow}, {"read", []uint64{0, 1<<32 + 4}, eperm},
		{"read", []uint64{0, 2 << 32}, allow}, {"read", []uint64{0, 0xffffffff}, eperm},
		{"write", []uint64{10, 0, 4}, allow}, {"write", []uint64{11, 0, 4}, eperm},
		{"write", []uint64{1, 0, 3}, eperm}, {"write", []uint64{1, 0, 3 + 1<<32}, allow},
		{"close", []uint64{0x3f}, allow}, {"close", []uint64{0x4f}, eperm},
		{"open", []uint64{8}, allow}, {"open", []uint64{7}, eperm}, {"open", []uint64{1 << 32}, allow},
	} {
		if got := run(t, prog, x86_64, nr(c.name), c.args...); got != c.want {
			t.Errorf("%s%v: got %#x, want %#x", c.name, c.args, got, c.want)
		}
	}
}

func BenchmarkCompile(b *testing.B) {
	for b.Loop() {
		p, _ := Parse(nil)
		if _, err := p.Compile(dockerCaps); err != nil {
			b.Fatal(err)
		}
	}
}
