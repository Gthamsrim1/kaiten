// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package shim

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/nameserver"
	"github.com/Gthamsrim1/kaiten/internal/nstest"
	"golang.org/x/sys/unix"
)

func TestShouldRestart(t *testing.T) {
	t.Setenv("KAITEN_ROOT", t.TempDir())
	c, _ := container.New("", container.Config{})
	cases := []struct {
		policy   string
		code     int
		restarts int
		want     bool
	}{
		{"", 1, 0, false}, {"no", 1, 0, false}, {"always", 0, 9, true}, {"unless-stopped", 0, 0, true},
		{"on-failure", 0, 0, false}, {"on-failure", 2, 100, true}, {"on-failure:3", 1, 2, true}, {"on-failure:3", 1, 3, false},
	}
	for _, tc := range cases {
		c.Config.Restart, c.State.Restarts = tc.policy, tc.restarts
		container.Save(c)
		if got := shouldRestart(c, tc.code); got != tc.want {
			t.Errorf("%q exit %d after %d restarts: %v", tc.policy, tc.code, tc.restarts, got)
		}
	}
	c.Config.Restart = "always"
	container.Save(c)
	os.WriteFile(container.Dir(c.ID, "stopped"), nil, 0o644)
	if shouldRestart(c, 1) {
		t.Error("restarted a container that was stopped by the user")
	}
}

func TestResolvConf(t *testing.T) {
	host := filepath.Join(t.TempDir(), "resolv.conf")
	os.WriteFile(host, []byte("# generated\nnameserver 127.0.0.53\nnameserver 10.0.0.1\nsearch lan\noptions edns0\n"), 0o644)

	pasta := resolvConf(&container.Container{Config: container.Config{Network: "pasta"}}, host)
	if !strings.Contains(pasta, "nameserver "+nameserver.Forward+"\n") || strings.Contains(pasta, "127.0.0.53") {
		t.Errorf("loopback resolver not forwarded:\n%s", pasta)
	}
	if !strings.Contains(pasta, "nameserver 10.0.0.1") || !strings.Contains(pasta, "search lan") || !strings.Contains(pasta, "options edns0") {
		t.Errorf("lost host settings:\n%s", pasta)
	}
	hostNet := resolvConf(&container.Container{Config: container.Config{Network: "host"}}, host)
	if !strings.Contains(hostNet, "127.0.0.53") {
		t.Errorf("host network must keep the host resolver:\n%s", hostNet)
	}
	custom := resolvConf(&container.Container{Config: container.Config{Network: "pasta", DNS: []string{"9.9.9.9"}}}, host)
	if !strings.HasPrefix(custom, "nameserver 9.9.9.9\n") || strings.Count(custom, "nameserver") != 1 {
		t.Errorf("--dns not applied:\n%s", custom)
	}
	if none := resolvConf(&container.Container{}, "/no/such/file"); !strings.Contains(none, "8.8.8.8") {
		t.Errorf("fallback resolvers missing:\n%s", none)
	}
}

func rootfsFixture(t *testing.T) (*container.Container, string) {
	t.Helper()
	t.Setenv("KAITEN_ROOT", t.TempDir())
	c, err := container.New("", container.Config{Hostname: "box", ExtraHosts: []string{"db:10.0.0.5"}, Network: "pod"})
	if err != nil {
		t.Fatal(err)
	}
	root := container.Dir(c.ID, "rootfs")
	if err := unix.Mount("tmpfs", root, "tmpfs", 0, ""); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { unix.Unmount(root, unix.MNT_DETACH) })
	os.MkdirAll(filepath.Join(root, "etc"), 0o755)
	os.Symlink("../run/systemd/resolve/stub-resolv.conf", filepath.Join(root, "etc/resolv.conf"))
	os.MkdirAll(filepath.Join(root, "var/lib/data"), 0o755)
	os.WriteFile(filepath.Join(root, "var/lib/data/seed"), []byte("from image"), 0o644)
	os.Symlink("/etc", filepath.Join(root, "escape"))
	return c, root
}

func TestEtcFiles(t *testing.T) {
	if !nstest.Inside(t, false) {
		return
	}
	c, root := rootfsFixture(t)
	if err := writeEtcFiles(c, root); err != nil {
		t.Fatal(err)
	}
	hosts, _ := os.ReadFile(filepath.Join(root, "etc/hosts"))
	for _, want := range []string{"127.0.0.1\tlocalhost", "127.0.0.1\tbox", "10.0.0.5\tdb"} {
		if !strings.Contains(string(hosts), want) {
			t.Errorf("hosts missing %q:\n%s", want, hosts)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(root, "etc/hostname")); string(b) != "box\n" {
		t.Errorf("hostname %q", b)
	}
	if info, err := os.Lstat(filepath.Join(root, "etc/resolv.conf")); err != nil || info.Mode()&os.ModeSymlink != 0 {
		t.Error("resolv.conf symlink was not replaced by a real file")
	}
}

func TestDevAndVolumes(t *testing.T) {
	if !nstest.Inside(t, false) {
		return
	}
	c, root := rootfsFixture(t)
	if err := mountDev(root, false, 0); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "dev/null"), []byte("discarded"), 0); err != nil {
		t.Errorf("/dev/null not usable: %v", err)
	}
	if link, _ := os.Readlink(filepath.Join(root, "dev/fd")); link != "/proc/self/fd" {
		t.Errorf("/dev/fd -> %q", link)
	}
	if _, err := os.Stat(filepath.Join(root, "dev/pts/ptmx")); err != nil {
		t.Error("devpts not mounted")
	}

	bindSrc := t.TempDir()
	os.WriteFile(filepath.Join(bindSrc, "f"), []byte("host"), 0o644)
	mounts := []container.Mount{
		{Type: "bind", Source: bindSrc, Target: "/srv", ReadOnly: true},
		{Type: "volume", Source: "data", Target: "/var/lib/data"},
		{Type: "tmpfs", Target: "/run/tmp"},
		{Type: "bind", Source: bindSrc, Target: "/escape/inside"},
	}
	if err := mountVolumes(root, mounts); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "srv/f")); string(b) != "host" {
		t.Errorf("bind mount content %q", b)
	}
	if err := os.WriteFile(filepath.Join(root, "srv/new"), nil, 0o644); err == nil {
		t.Error("read-only bind mount is writable")
	}
	if b, _ := os.ReadFile(filepath.Join(container.VolumeDir("data"), "seed")); string(b) != "from image" {
		t.Errorf("new volume not seeded from the image: %q", b)
	}
	var st unix.Statfs_t
	unix.Statfs(filepath.Join(root, "run/tmp"), &st)
	if st.Type != unix.TMPFS_MAGIC {
		t.Error("tmpfs not mounted")
	}
	if _, err := os.Stat("/etc/inside"); err == nil {
		t.Fatal("an image symlink redirected a mount onto the host")
	}
	if _, err := os.Stat(filepath.Join(root, "etc/inside/f")); err != nil {
		t.Errorf("symlinked target not resolved inside the root: %v", err)
	}
	_ = c
}
