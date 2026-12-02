// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package seccomp

import (
	"errors"
	"runtime"
	"sort"

	"golang.org/x/sys/unix"
)

type table struct {
	name  string
	audit uint32
	nums  map[string]uint32
}

var ErrUnsupported = errors.New("seccomp: no syscall table for " + runtime.GOARCH)

const enosys = unix.SECCOMP_RET_ERRNO | uint32(unix.ENOSYS)

type leaf struct {
	lo    uint32
	ret   uint32
	conds []cond
}

type cond struct {
	args []Arg
	ret  uint32
}

func (p *Profile) Compile(caps map[string]bool) ([]unix.SockFilter, error) {
	if len(arches) == 0 {
		return nil, ErrUnsupported
	}
	def, err := action(p.DefaultAction, p.DefaultErrnoRet)
	if err != nil {
		return nil, err
	}
	var uts unix.Utsname
	unix.Uname(&uts)
	kernel := version(unix.ByteSliceToString(uts.Release[:]))

	var a asm
	a.load(offArch)
	starts := make([]int, len(arches))
	for i, t := range arches {
		starts[i] = a.label()
		other := a.label()
		a.jump(unix.BPF_JEQ, t.audit, next, other)
		a.far(starts[i])
		a.mark(other)
	}
	a.ret(unix.SECCOMP_RET_KILL_PROCESS)

	for i, t := range arches {
		leaves, max, err := p.leaves(t, arches[0].name, caps, kernel, def)
		if err != nil {
			return nil, err
		}
		a.mark(starts[i])
		a.load(offNr)
		known := a.label()
		a.jump(unix.BPF_JGT, max, next, known)
		a.ret(enosys)
		a.mark(known)
		if err := a.tree(leaves); err != nil {
			return nil, err
		}
	}
	return a.assemble()
}

func (p *Profile) leaves(t table, host string, caps map[string]bool, kernel [2]int, def uint32) ([]leaf, uint32, error) {
	rules := map[uint32]*leaf{}
	for nr := range invert(t.nums) {
		rules[nr] = &leaf{lo: nr, ret: def}
	}
	set := map[uint32]bool{}
	for _, r := range p.Syscalls {
		if !r.applies(host, caps, kernel) {
			continue
		}
		ret, err := action(r.Action, r.ErrnoRet)
		if err != nil {
			return nil, 0, err
		}
		names := r.Names
		if r.Name != "" {
			names = append(names[:len(names):len(names)], r.Name)
		}
		for _, name := range names {
			nr, ok := t.nums[name]
			switch {
			case !ok:
			case len(r.Args) > 0:
				rules[nr].conds = append(rules[nr].conds, cond{r.Args, ret})
			case !set[nr]:
				rules[nr].ret, set[nr] = ret, true
			}
		}
	}

	nrs := make([]uint32, 0, len(rules))
	for nr := range rules {
		nrs = append(nrs, nr)
	}
	sort.Slice(nrs, func(i, j int) bool { return nrs[i] < nrs[j] })
	var out []leaf
	add := func(l leaf) {
		if n := len(out); n > 0 && out[n-1].conds == nil && l.conds == nil && out[n-1].ret == l.ret {
			return
		}
		out = append(out, l)
	}
	for i, nr := range nrs {
		if i == 0 && nr > 0 {
			add(leaf{lo: 0, ret: enosys})
		} else if i > 0 && nr > nrs[i-1]+1 {
			add(leaf{lo: nrs[i-1] + 1, ret: enosys})
		}
		add(*rules[nr])
	}
	return out, nrs[len(nrs)-1], nil
}

func invert(m map[string]uint32) map[uint32]bool {
	out := make(map[uint32]bool, len(m))
	for _, nr := range m {
		out[nr] = true
	}
	return out
}

func (a *asm) tree(leaves []leaf) error {
	if len(leaves) == 1 {
		l := leaves[0]
		for _, c := range l.conds {
			fail := a.label()
			for _, arg := range c.args {
				if err := a.cond(arg, fail); err != nil {
					return err
				}
			}
			a.ret(c.ret)
			a.mark(fail)
		}
		a.ret(l.ret)
		return nil
	}
	mid := len(leaves) / 2
	right, left := a.label(), a.label()
	a.jump(unix.BPF_JGE, leaves[mid].lo, next, left)
	a.far(right)
	a.mark(left)
	if err := a.tree(leaves[:mid]); err != nil {
		return err
	}
	a.mark(right)
	return a.tree(leaves[mid:])
}
