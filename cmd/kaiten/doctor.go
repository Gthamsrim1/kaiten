// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

type check struct {
	what     string
	ok       bool
	fix      string
	optional bool
}

func cmdDoctor(args []string) {
	newCommand("doctor", "").parse(args)
	pm := packageManager()
	u, _ := user.Current()
	checks := []check{
		{what: "Linux 5.11 or newer (rootless overlayfs)", ok: kernelAtLeast(5, 11), fix: "upgrade the kernel"},
		userNamespaces(u.Username),
		{what: "subordinate uids and gids for " + u.Username, ok: hasSubIDs(u),
			fix: "sudo usermod --add-subuids 100000-165535 --add-subgids 100000-165535 " + u.Username},
		{what: "newuidmap and newgidmap (images that switch users)", ok: lookPathOK("newuidmap") && lookPathOK("newgidmap"), fix: pm.install("uidmap")},
		{what: "nsenter (exec)", ok: lookPathOK("nsenter"), fix: pm.install("nsenter")},
		{what: "/dev/fuse (image filesystem)", ok: exists("/dev/fuse"), fix: "sudo modprobe fuse"},
		{what: "pasta (private networks and -p)", ok: lookPathOK("pasta"), fix: pm.install("passt"), optional: true},
		{what: "systemd user session (--memory, --cpus, --pids-limit, pause, stats)",
			ok:  exec.Command("systemctl", "--user", "show-environment").Run() == nil,
			fix: "log in through systemd-logind, or: sudo loginctl enable-linger " + u.Username, optional: true},
		{what: "containers start at boot (--restart always, unless-stopped)", ok: bootEnabled(), fix: "kaiten system boot --enable", optional: true},
	}

	failed := false
	for _, c := range checks {
		switch {
		case c.ok:
			fmt.Println(good("●"), c.what)
		case c.optional:
			fmt.Println(warn("!"), c.what, dimmed("(optional)"))
			fmt.Println("   ", dimmed("fix:"), c.fix)
		default:
			failed = true
			fmt.Println(bad("✕"), c.what)
			fmt.Println("   ", dimmed("fix:"), c.fix)
		}
	}
	if failed {
		os.Exit(1)
	}
	fmt.Println(good("ready:"), "kaiten run --rm alpine echo hello")
}

func userNamespaces(name string) check {
	c := check{what: "unprivileged user namespaces"}
	cmd := exec.Command("/proc/self/exe", "version")
	cmd.SysProcAttr = &syscall.SysProcAttr{Cloneflags: syscall.CLONE_NEWUSER,
		UidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getuid(), Size: 1}}}
	cmd.Stdout = nil
	if c.ok = cmd.Run() == nil; c.ok {
		return c
	}
	self, _ := os.Executable()
	switch {
	case readTrim("/proc/sys/kernel/apparmor_restrict_unprivileged_userns") == "1":
		c.fix = "AppArmor blocks them (Ubuntu 23.10+); allow kaiten with:\n" +
			"    printf 'abi <abi/4.0>,\\ninclude <tunables/global>\\nprofile kaiten " + self +
			" flags=(unconfined) {\\n  userns,\\n}\\n' | sudo tee /etc/apparmor.d/kaiten && sudo apparmor_parser -r /etc/apparmor.d/kaiten"
	case readTrim("/proc/sys/kernel/unprivileged_userns_clone") == "0":
		c.fix = "sudo sysctl -w kernel.unprivileged_userns_clone=1"
	default:
		c.fix = "sudo sysctl -w user.max_user_namespaces=15000"
	}
	return c
}

func hasSubIDs(u *user.User) bool {
	for _, f := range []string{"/etc/subuid", "/etc/subgid"} {
		data, _ := os.ReadFile(f)
		found := false
		for _, line := range strings.Split(string(data), "\n") {
			if who, _, _ := strings.Cut(line, ":"); who == u.Username || who == u.Uid {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func kernelAtLeast(major, minor int) bool {
	var uts unix.Utsname
	unix.Uname(&uts)
	var a, b int
	fmt.Sscanf(unix.ByteSliceToString(uts.Release[:]), "%d.%d", &a, &b)
	return a > major || a == major && b >= minor
}

type pkgMgr struct{ cmd, uidmap, nsenter string }

func (p pkgMgr) install(dep string) string {
	name := map[string]string{"uidmap": p.uidmap, "nsenter": p.nsenter, "passt": "passt"}[dep]
	if p.cmd == "" {
		return "install " + dep + " with your package manager"
	}
	return "sudo " + p.cmd + " " + name
}

func packageManager() pkgMgr {
	ids := osRelease("ID") + " " + osRelease("ID_LIKE")
	for _, m := range []struct {
		id string
		pm pkgMgr
	}{
		{"debian", pkgMgr{"apt install", "uidmap", "util-linux"}},
		{"ubuntu", pkgMgr{"apt install", "uidmap", "util-linux"}},
		{"fedora", pkgMgr{"dnf install", "shadow-utils", "util-linux"}},
		{"rhel", pkgMgr{"dnf install", "shadow-utils", "util-linux"}},
		{"arch", pkgMgr{"pacman -S", "shadow", "util-linux"}},
		{"suse", pkgMgr{"zypper install", "shadow", "util-linux"}},
		{"alpine", pkgMgr{"apk add", "shadow-uidmap", "util-linux-misc"}},
	} {
		if strings.Contains(" "+ids+" ", " "+m.id+" ") {
			return m.pm
		}
	}
	return pkgMgr{}
}

func osRelease(key string) string {
	f, err := os.Open("/etc/os-release")
	if err != nil {
		return ""
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		if v, ok := strings.CutPrefix(s.Text(), key+"="); ok {
			return strings.Trim(v, `"`)
		}
	}
	return ""
}

func readTrim(p string) string { b, _ := os.ReadFile(p); return strings.TrimSpace(string(b)) }

func exists(p string) bool { _, err := os.Stat(p); return err == nil }
