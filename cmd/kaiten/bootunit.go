// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/home"
)

const bootService = "kaiten-boot.service"

func enableBoot() {
	if out, err := userctl("show-environment"); err != nil {
		fatalf("no systemd user session (%s); without systemd, start containers from cron instead: @reboot %s system boot", out, stablePath())
	}
	unit := filepath.Join(userUnits(), bootService)
	if err := os.MkdirAll(filepath.Dir(unit), 0o755); err != nil {
		fatal(err)
	}
	if err := home.WriteFile(unit, []byte(bootUnit()), 0o644); err != nil {
		fatal(err)
	}
	for _, args := range [][]string{{"daemon-reload"}, {"enable", bootService}} {
		if out, err := userctl(args...); err != nil {
			fatalf("systemctl --user %s: %v %s", strings.Join(args, " "), err, out)
		}
	}
	if !lingers() {
		if out, err := exec.Command("loginctl", "enable-linger").CombinedOutput(); err != nil {
			fatalf("%s is enabled, but it only runs once you log in (%s); to start containers at boot: sudo loginctl enable-linger %s",
				bootService, strings.TrimSpace(string(out)), username())
		}
	}
	fmt.Println(good("●"), "containers with --restart always or unless-stopped now start when this machine boots")
	list, _ := container.List()
	for _, c := range list {
		if c.Config.RestartsAtBoot() {
			fmt.Println("   ", c.Name)
		}
	}
}

func disableBoot() {
	if out, err := userctl("disable", bootService); err != nil {
		fatalf("systemctl --user disable: %v %s", err, out)
	}
	os.Remove(filepath.Join(userUnits(), bootService))
	userctl("daemon-reload")
	fmt.Println(good("●"), "containers no longer start at boot", dimmed("(lingering is unchanged: loginctl disable-linger turns it off)"))
}

func bootEnabled() bool {
	for _, dir := range []string{userUnits(), "/etc/systemd/user"} {
		if _, err := os.Lstat(filepath.Join(dir, "default.target.wants", bootService)); err == nil {
			return lingers()
		}
	}
	return false
}

func hintBoot(c container.Config) {
	if !c.RestartsAtBoot() || !lookPathOK("systemctl") || bootEnabled() {
		return
	}
	seen := home.Path("boot-hint")
	if exists(seen) {
		return
	}
	os.WriteFile(seen, nil, 0o644)
	fmt.Fprintln(os.Stderr, "kaiten: restart policies do not survive a reboot yet; to start these containers at boot: kaiten system boot --enable")
}

func bootUnit() string {
	env := ""
	for _, k := range []string{"PATH", "KAITEN_ROOT", "XDG_DATA_HOME"} {
		if v := os.Getenv(k); v != "" {
			env += "Environment=" + unitQuote(k+"="+v) + "\n"
		}
	}
	return fmt.Sprintf(`[Unit]
Description=Start kaiten containers that restart always or unless stopped

[Service]
Type=oneshot
RemainAfterExit=yes
KillMode=process
%sExecStart=%s system boot

[Install]
WantedBy=default.target
`, env, strings.ReplaceAll(unitQuote(stablePath()), "$", "$$"))
}

func unitQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%", "\n", `\n`).Replace(s) + `"`
}

func stablePath() string {
	self, err := os.Executable()
	if err != nil {
		fatal(err)
	}
	real, _ := filepath.EvalSymlinks(self)
	if p, err := exec.LookPath("kaiten"); err == nil {
		if p, err = filepath.Abs(p); err == nil {
			if target, _ := filepath.EvalSymlinks(p); target == real {
				return p
			}
		}
	}
	return self
}

func userUnits() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		dir = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(dir, "systemd", "user")
}

func lingers() bool { return exists("/var/lib/systemd/linger/" + username()) }

func username() string {
	u, err := user.Current()
	if err != nil {
		return os.Getenv("USER")
	}
	return u.Username
}

func userctl(args ...string) (string, error) {
	out, err := exec.Command("systemctl", append([]string{"--user"}, args...)...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}
