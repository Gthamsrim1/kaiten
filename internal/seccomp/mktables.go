// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build ignore

package main

import (
	"bytes"
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const unified = 424

const license = `// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.
`

type arch struct {
	goarch, name string
	audit        uint32
}

var files = []struct {
	goarch string
	native arch
	compat arch
}{
	{"amd64", arch{"amd64", "amd64", 0xc000003e}, arch{"386", "x86", 0x40000003}},
	{"arm64", arch{"arm64", "arm64", 0xc00000b7}, arch{"arm", "arm", 0x40000028}},
}

var armPrivate = map[string]uint32{"breakpoint": 0xf0001, "cacheflush": 0xf0002, "usr26": 0xf0003, "usr32": 0xf0004, "set_tls": 0xf0005, "get_tls": 0xf0006}

func main() {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "golang.org/x/sys").Output()
	check(err)
	xsys := filepath.Join(strings.TrimSpace(string(out)), "unix")
	newer := header("/usr/include/x86_64-linux-gnu/asm/unistd_64.h")

	for _, f := range files {
		var b bytes.Buffer
		fmt.Fprintf(&b, "%s\n//go:build %s\n\npackage seccomp\n\n", license, f.goarch)
		b.WriteString("var arches = []table{\n")
		for _, a := range []arch{f.native, f.compat} {
			nums := xsysTable(filepath.Join(xsys, "zsysnum_linux_"+a.goarch+".go"))
			for n, nr := range newer {
				if _, ok := nums[n]; !ok && nr >= unified {
					nums[n] = nr
				}
			}
			if a.goarch == "arm" {
				for n, nr := range armPrivate {
					nums[n] = nr
				}
			}
			fmt.Fprintf(&b, "{name: %q, audit: %#x, nums: map[string]uint32{\n", a.name, a.audit)
			names := make([]string, 0, len(nums))
			for n := range nums {
				names = append(names, n)
			}
			sort.Strings(names)
			for _, n := range names {
				fmt.Fprintf(&b, "%q: %d,\n", n, nums[n])
			}
			b.WriteString("}},\n")
		}
		b.WriteString("}\n")
		src, err := format.Source(b.Bytes())
		check(err)
		check(os.WriteFile("zsysnum_"+f.goarch+".go", src, 0o644))
	}
}

func xsysTable(path string) map[string]uint32 {
	data, err := os.ReadFile(path)
	check(err)
	return parse(data, regexp.MustCompile(`(?m)^\s*SYS_(\w+)\s*=\s*(\d+)`), strings.ToLower)
}

func header(path string) map[string]uint32 {
	data, err := os.ReadFile(path)
	check(err)
	return parse(data, regexp.MustCompile(`(?m)^#define __NR_(\w+)\s+(\d+)`), func(s string) string { return s })
}

func parse(data []byte, re *regexp.Regexp, name func(string) string) map[string]uint32 {
	out := map[string]uint32{}
	for _, m := range re.FindAllSubmatch(data, -1) {
		nr, err := strconv.ParseUint(string(m[2]), 10, 32)
		check(err)
		out[name(string(m[1]))] = uint32(nr)
	}
	return out
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
