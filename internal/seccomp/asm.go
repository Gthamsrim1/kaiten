// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package seccomp

import (
	"fmt"

	"golang.org/x/sys/unix"
)

const (
	offNr   = 0
	offArch = 4
	offArgs = 16
)

const next = -1

type asm struct {
	prog   []unix.SockFilter
	labels []int
	refs   []ref
}

type ref struct {
	pc, label int
	jt        bool
}

func (a *asm) label() int {
	a.labels = append(a.labels, -1)
	return len(a.labels) - 1
}

func (a *asm) mark(l int) { a.labels[l] = len(a.prog) }

func (a *asm) stmt(code uint16, k uint32) {
	a.prog = append(a.prog, unix.SockFilter{Code: code, K: k})
}

func (a *asm) load(off uint32) { a.stmt(unix.BPF_LD|unix.BPF_W|unix.BPF_ABS, off) }
func (a *asm) ret(v uint32)    { a.stmt(unix.BPF_RET|unix.BPF_K, v) }

func (a *asm) jump(op uint16, k uint32, jt, jf int) {
	pc := len(a.prog)
	a.stmt(unix.BPF_JMP|op|unix.BPF_K, k)
	if jt != next {
		a.refs = append(a.refs, ref{pc, jt, true})
	}
	if jf != next {
		a.refs = append(a.refs, ref{pc, jf, false})
	}
}

func (a *asm) far(l int) {
	a.refs = append(a.refs, ref{len(a.prog), l, false})
	a.stmt(unix.BPF_JMP|unix.BPF_JA, 0)
}

func (a *asm) assemble() ([]unix.SockFilter, error) {
	for _, r := range a.refs {
		d := a.labels[r.label] - r.pc - 1
		ins := &a.prog[r.pc]
		switch {
		case ins.Code == unix.BPF_JMP|unix.BPF_JA:
			ins.K = uint32(d)
		case d < 0 || d > 255:
			return nil, fmt.Errorf("seccomp: jump of %d instructions is out of range", d)
		case r.jt:
			ins.Jt = uint8(d)
		default:
			ins.Jf = uint8(d)
		}
	}
	if len(a.prog) > unix.BPF_MAXINSNS {
		return nil, fmt.Errorf("seccomp: filter has %d instructions, the kernel allows %d", len(a.prog), unix.BPF_MAXINSNS)
	}
	return a.prog, nil
}

func (a *asm) cond(arg Arg, fail int) error {
	lo, hi := offArgs+8*uint32(arg.Index), offArgs+8*uint32(arg.Index)+4
	v, vlo := uint32(arg.Value>>32), uint32(arg.Value)
	pass := a.label()
	switch arg.Op {
	case "SCMP_CMP_EQ":
		a.load(lo)
		a.jump(unix.BPF_JEQ, vlo, next, fail)
		a.load(hi)
		a.jump(unix.BPF_JEQ, v, next, fail)
	case "SCMP_CMP_NE":
		a.load(lo)
		a.jump(unix.BPF_JEQ, vlo, next, pass)
		a.load(hi)
		a.jump(unix.BPF_JEQ, v, fail, next)
	case "SCMP_CMP_MASKED_EQ":
		w, wlo := uint32(arg.ValueTwo>>32), uint32(arg.ValueTwo)
		a.load(lo)
		a.stmt(unix.BPF_ALU|unix.BPF_AND|unix.BPF_K, vlo)
		a.jump(unix.BPF_JEQ, wlo, next, fail)
		a.load(hi)
		a.stmt(unix.BPF_ALU|unix.BPF_AND|unix.BPF_K, v)
		a.jump(unix.BPF_JEQ, w, next, fail)
	case "SCMP_CMP_LT", "SCMP_CMP_LE", "SCMP_CMP_GT", "SCMP_CMP_GE":
		less, more := pass, fail
		if arg.Op == "SCMP_CMP_GT" || arg.Op == "SCMP_CMP_GE" {
			less, more = fail, pass
		}
		a.load(hi)
		a.jump(unix.BPF_JGT, v, more, next)
		a.jump(unix.BPF_JEQ, v, next, less)
		a.load(lo)
		switch arg.Op {
		case "SCMP_CMP_LT":
			a.jump(unix.BPF_JGE, vlo, fail, next)
		case "SCMP_CMP_LE":
			a.jump(unix.BPF_JGT, vlo, fail, next)
		case "SCMP_CMP_GT":
			a.jump(unix.BPF_JGT, vlo, next, fail)
		case "SCMP_CMP_GE":
			a.jump(unix.BPF_JGE, vlo, next, fail)
		}
	default:
		return fmt.Errorf("seccomp operator %q is not supported", arg.Op)
	}
	a.mark(pass)
	return nil
}
