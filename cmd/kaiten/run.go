// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/Gthamsrim1/kaiten/internal/console"
	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/lazy"
	"github.com/Gthamsrim1/kaiten/internal/network"
	"github.com/Gthamsrim1/kaiten/internal/registry"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
)

type runFlags struct {
	*command
	name, user, workdir, hostname, network, entrypoint, restart, memory, pull, stopSignal, gpus   *string
	env, envFile, volumes, tmpfs, ports, dns, hosts, labels, capAdd, capDrop, securityOpt, logOpt *list
	devices, ulimits                                                                              *list
	detach, interactive, tty, rm, readOnly, init, privileged, publishAll                          *bool
	cpus                                                                                          *string
	pids, stopTimeout                                                                             *int
	health                                                                                        *healthFlags
}

func newRunFlags(name string) *runFlags {
	c := newCommand(name, "[OPTIONS] IMAGE [COMMAND] [ARG...]")
	return &runFlags{
		command:     c,
		name:        c.string("name", "", "assign a name to the container"),
		user:        c.string("u,user", "", "username or UID[:GID]"),
		workdir:     c.string("w,workdir", "", "working directory inside the container"),
		hostname:    c.string("h,hostname", "", "container hostname"),
		network:     c.string("network,net", "", "network: pasta (default), host, none, container:NAME"),
		gpus:        c.string("gpus", "", "'all' passes the host's GPU devices through"),
		devices:     c.list("device", "add a host device: /dev/HOST[:/dev/CONTAINER][:rwm]"),
		ulimits:     c.list("ulimit", "set a resource limit: NAME=SOFT[:HARD], e.g. nofile=1024:2048"),
		entrypoint:  c.string("entrypoint", "", "override the image entrypoint"),
		restart:     c.string("restart", "no", "restart policy: no, always, unless-stopped, on-failure[:N]"),
		memory:      c.string("m,memory", "", "memory limit (e.g. 512m, 2g)"),
		cpus:        c.string("cpus", "", "number of CPUs (e.g. 1.5)"),
		pull:        c.string("pull", "missing", "pull image: always, missing, never"),
		stopSignal:  c.string("stop-signal", "", "signal used by stop"),
		pids:        c.int("pids-limit", 0, "maximum number of processes"),
		stopTimeout: c.int("stop-timeout", 10, "seconds to wait before killing on stop"),
		env:         c.list("e,env", "set environment variable (KEY=VALUE or KEY)"),
		envFile:     c.list("env-file", "read environment variables from a file"),
		volumes:     c.list("v,volume", "bind mount or named volume: SRC:DST[:ro]"),
		tmpfs:       c.list("tmpfs", "mount a tmpfs at the path"),
		ports:       c.list("p,publish", "publish a port: [IP:]HOST:CONTAINER[/udp]"),
		dns:         c.list("dns", "custom DNS server"),
		hosts:       c.list("add-host", "add a host entry (host:ip)"),
		labels:      c.list("l,label", "set metadata (key=value)"),
		capAdd:      c.list("cap-add", "add a Linux capability"),
		capDrop:     c.list("cap-drop", "drop a Linux capability"),
		securityOpt: c.list("security-opt", "seccomp=unconfined|PROFILE.json, no-new-privileges"),
		logOpt:      c.list("log-opt", "log rotation: max-size=20m, max-file=5"),
		detach:      c.bool("d,detach", "run in the background and print the container ID"),
		interactive: c.bool("i,interactive", "keep STDIN open"),
		tty:         c.bool("t,tty", "allocate a pseudo-TTY"),
		rm:          c.bool("rm", "remove the container when it exits"),
		readOnly:    c.bool("read-only", "mount the root filesystem read-only"),
		init:        c.bool("init", "run an init that forwards signals and reaps zombies"),
		privileged:  c.bool("privileged", "keep all capabilities and unmask /proc and /sys"),
		publishAll:  c.bool("P,publish-all", "publish every exposed port on the same host port"),
		health:      newHealthFlags(c),
	}
}

func cmdRun(args []string) {
	f := newRunFlags("run")
	c := f.create(f.parse(args))
	var code int
	var err error
	if !*f.detach && console.Enabled() {
		code, err = console.Run(c)
	} else {
		code, err = runtime.Start(c, !*f.detach)
	}
	if err != nil {
		fatal(err)
	}
	if *f.detach {
		if colorful {
			fmt.Printf("  %s started %s %s\n", good("●"), accent(c.Name), dimmed(c.ShortID()[:8]))
			if p := portList(c); p != "" {
				fmt.Printf("    %s\n", p)
			}
		} else {
			fmt.Println(c.ID)
		}
	}
	os.Exit(code)
}

func cmdCreate(args []string) {
	f := newRunFlags("create")
	fmt.Println(f.create(f.parse(args)).ID)
}

func cmdStart(args []string) {
	cmd := newCommand("start", "[OPTIONS] CONTAINER [CONTAINER...]")
	attach := cmd.bool("a,attach", "attach output and forward signals")
	names := cmd.parse(args)
	if len(names) == 0 {
		cmd.Usage()
		os.Exit(1)
	}
	for _, n := range names {
		c, err := container.Find(n)
		if err != nil {
			fatal(err)
		}
		code, err := runtime.Start(c, *attach)
		if err != nil {
			fatal(err)
		}
		if *attach {
			os.Exit(code)
		}
		fmt.Println(n)
	}
}

func (f *runFlags) create(args []string) *container.Container {
	if len(args) == 0 {
		f.Usage()
		os.Exit(1)
	}
	img, err := registry.EnsureLazy(args[0], *f.pull, os.Stderr)
	if err != nil {
		fatal(err)
	}
	if err := lazy.Start(img, args[0]); err != nil {
		fatal(err)
	}
	cfg, err := f.config(img, args[0], args[1:])
	if err != nil {
		fatal(err)
	}
	c, err := container.New(*f.name, cfg)
	if err != nil {
		fatal(err)
	}
	hintBoot(cfg)
	return c
}

func (f *runFlags) config(img *image.Image, ref string, cmd []string) (container.Config, error) {
	ic := img.Config
	cfg := container.Config{
		Image: ref, ImageID: img.ID, Env: append([]string(nil), ic.Env...),
		WorkDir: ic.WorkingDir, User: ic.User, Hostname: *f.hostname, Tty: *f.tty,
		Interactive: *f.interactive, Network: *f.network, DNS: *f.dns, ExtraHosts: *f.hosts,
		ReadOnly: *f.readOnly, AutoRemove: *f.rm, StopSignal: ic.StopSignal, StopTimeout: *f.stopTimeout,
		Restart: *f.restart, PidsLimit: int64(*f.pids), Init: *f.init, Privileged: *f.privileged,
		CapAdd: *f.capAdd, CapDrop: *f.capDrop, Labels: map[string]string{},
	}

	entrypoint := ic.Entrypoint
	if *f.entrypoint != "" {
		entrypoint, ic.Cmd = []string{*f.entrypoint}, nil
	}
	if len(cmd) == 0 {
		cmd = ic.Cmd
	}
	cfg.Cmd = append(append([]string(nil), entrypoint...), cmd...)

	if *f.user != "" {
		cfg.User = *f.user
	}
	if *f.workdir != "" {
		cfg.WorkDir = *f.workdir
	}
	if *f.stopSignal != "" {
		cfg.StopSignal = *f.stopSignal
	}
	if err := container.CheckRestart(*f.restart); err != nil {
		return cfg, err
	}
	if *f.restart != "no" && *f.rm {
		return cfg, errors.New("--restart and --rm cannot be combined")
	}

	if err := cfg.ApplySecurityOpt(*f.securityOpt); err != nil {
		return cfg, err
	}
	if err := cfg.ApplyLogOpt(*f.logOpt); err != nil {
		return cfg, err
	}
	var err error
	if cfg.Env, err = container.MergeEnv(cfg.Env, *f.envFile, *f.env); err != nil {
		return cfg, err
	}
	if cfg.Memory, err = container.ParseBytes(*f.memory); err != nil {
		return cfg, err
	}
	if *f.cpus != "" {
		if cfg.CPUs, err = strconv.ParseFloat(*f.cpus, 64); err != nil {
			return cfg, fmt.Errorf("invalid --cpus %q", *f.cpus)
		}
	}
	for _, l := range *f.labels {
		k, v, _ := strings.Cut(l, "=")
		cfg.Labels[k] = v
	}
	if cfg.Mounts, err = container.ParseMounts(*f.volumes, *f.tmpfs); err != nil {
		return cfg, err
	}
	if cfg.Ports, err = container.ParsePorts(*f.ports, *f.publishAll, ic.ExposedPorts); err != nil {
		return cfg, err
	}
	if cfg.Devices, err = container.ParseDevices(*f.devices, *f.gpus); err != nil {
		return cfg, err
	}
	if cfg.Ulimits, err = container.ParseUlimits(*f.ulimits); err != nil {
		return cfg, err
	}
	if cfg.Healthcheck, err = f.health.apply(ic.Healthcheck); err != nil {
		return cfg, err
	}
	if n, nerr := network.Get(cfg.Network); nerr == nil {
		cfg.Pod, cfg.Network = network.PodName(n.Name), "pasta"
		cfg.Networks = []container.Attachment{{Network: n.Name, Bridge: network.Bridge}}
	}
	if cfg.Network, err = pickNetwork(cfg.Network, len(cfg.Ports) > 0); err != nil {
		return cfg, err
	}
	if cfg.Network == "pasta" && len(*f.ports) == 0 && !*f.publishAll {
		cfg.Ports = exposedOnLoopback(ic.ExposedPorts)
	}
	return cfg, nil
}

func pickNetwork(n string, publishes bool) (string, error) {
	switch n {
	case "", "bridge", "pasta", "default":
		if _, err := exec.LookPath("pasta"); err == nil {
			return "pasta", nil
		}
		if n == "pasta" {
			return "", errors.New("pasta not found: install the passt package")
		}
		if publishes {
			fmt.Fprintln(os.Stderr, "kaiten: pasta not installed (apt install passt); using host network, ports are not remapped")
		}
		return "host", nil
	case "host", "none":
		return n, nil
	}
	if name, ok := strings.CutPrefix(n, "container:"); ok {
		if publishes {
			return "", errors.New("conflicting options: --network container:NAME cannot publish ports")
		}
		owner, err := container.Find(name)
		if err != nil {
			return "", err
		}
		return "container:" + owner.ID, nil
	}
	return "", fmt.Errorf("unsupported network %q (use pasta, host, none or container:NAME)", n)
}
