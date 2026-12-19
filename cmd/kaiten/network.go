// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/events"
	"github.com/Gthamsrim1/kaiten/internal/network"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
	"github.com/Gthamsrim1/kaiten/internal/shim"
)

func cmdNetwork(args []string) {
	dispatch(map[string]func([]string){"create": networkCreate, "ls": networkList, "list": networkList,
		"rm": networkRemove, "remove": networkRemove, "inspect": networkInspect, "prune": networkPrune,
		"connect": networkConnect, "disconnect": networkDisconnect}, args)
}

func networkCreate(args []string) {
	cmd := newCommand("network create", "[OPTIONS] NETWORK")
	labels := cmd.list("label", "set metadata (key=value)")
	cmd.string("d,driver", "bridge", "only bridge is supported")
	names := cmd.parse(args)
	if len(names) != 1 {
		cmd.Usage()
		os.Exit(1)
	}
	l := map[string]string{}
	for _, kv := range *labels {
		k, v, _ := strings.Cut(kv, "=")
		l[k] = v
	}
	n, err := network.Create(names[0], l)
	if err != nil {
		fatal(err)
	}
	fmt.Println(n.ID)
}

type networkRow struct {
	ID, Name, Driver, Scope, Subnet string
	CreatedAt                       time.Time
	labels                          map[string]string
}

func (r networkRow) Labels() string {
	return psRow{c: &container.Container{Config: container.Config{Labels: r.labels}}}.Labels()
}

func networkList(args []string) {
	cmd := newCommand("network ls", "[OPTIONS]")
	quiet := cmd.bool("q,quiet", "only print network IDs")
	format := cmd.string("format", "", "Go template, 'table TEMPLATE' or 'json'")
	cmd.parse(args)
	list, _ := network.List()
	var rows []any
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 3, ' ', 0)
	if !*quiet && *format == "" {
		fmt.Fprintln(w, "NETWORK ID\tNAME\tDRIVER\tSUBNET\tCONTAINERS")
	}
	for _, n := range list {
		switch {
		case *quiet:
			fmt.Println(n.ID[:12])
		case *format != "":
			rows = append(rows, networkRow{ID: n.ID[:12], Name: n.Name, Driver: "bridge", Scope: "local", Subnet: n.CIDR(), CreatedAt: n.Created, labels: n.Labels})
		default:
			fmt.Fprintf(w, "%s\t%s\tbridge\t%s\t%d\n", n.ID[:12], n.Name, n.CIDR(), len(network.Users(n.Name)))
		}
	}
	w.Flush()
	if *format != "" {
		printFormatted(*format, rows, map[string]string{"ID": "NETWORK ID", "Name": "NAME", "Driver": "DRIVER", "Scope": "SCOPE", "Subnet": "SUBNET"})
	}
}

func networkConnect(args []string) { changeNetwork("connect", runtime.Connect, args) }

func networkDisconnect(args []string) { changeNetwork("disconnect", runtime.Disconnect, args) }

func changeNetwork(name string, change func(id, network string) (*container.Container, error), args []string) {
	cmd := newCommand("network "+name, "NETWORK CONTAINER")
	rest := cmd.parse(args)
	if len(rest) != 2 {
		cmd.Usage()
		os.Exit(1)
	}
	c, err := container.Find(rest[1])
	if err != nil {
		fatal(err)
	}
	if c, err = change(c.ID, rest[0]); err != nil {
		fatal(err)
	}
	if n, err := network.Get(rest[0]); err == nil {
		events.Record("network", name, n.ID, events.Named(n.Name, "container", c.ID))
	}
	if c.State.Pid > 0 {
		if err := shim.WriteResolvConf(c); err != nil {
			fatal(err)
		}
	}
}

func networkRemove(args []string) {
	failed := false
	for _, name := range newCommand("network rm", "NETWORK...").parse(args) {
		if err := runtime.RemoveNetwork(name); err != nil {
			fmt.Fprintln(os.Stderr, "kaiten:", err)
			failed = true
			continue
		}
		fmt.Println(name)
	}
	if failed {
		os.Exit(1)
	}
}

func networkPrune(args []string) {
	cmd := newCommand("network prune", "[OPTIONS]")
	p := newPruning(cmd.pruneFlags())
	cmd.parsePrune(args)
	list, _ := network.List()
	for _, n := range list {
		if len(network.Users(n.Name)) == 0 {
			p.networks = append(p.networks, n.Name)
		}
	}
	p.run()
}

func networkInspect(args []string) {
	var out []any
	for _, name := range newCommand("network inspect", "NETWORK...").parse(args) {
		n, err := network.Get(name)
		if err != nil {
			fatal(err)
		}
		members := map[string]any{}
		for _, c := range network.Users(name) {
			entry := map[string]string{"Name": c.Name}
			if ip := network.Members(name)[c.ID]; ip != "" {
				entry["IPv4Address"] = ip + "/24"
			}
			members[c.ID] = entry
		}
		out = append(out, map[string]any{"Name": n.Name, "Id": n.ID, "Created": n.Created, "Scope": "local", "Driver": "bridge",
			"IPAM":       map[string]any{"Driver": "default", "Config": []map[string]string{{"Subnet": n.CIDR()}}},
			"Containers": members, "Labels": n.Labels})
	}
	data, _ := json.MarshalIndent(out, "", "    ")
	fmt.Println(string(data))
}
