// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/lazy"
	"github.com/Gthamsrim1/kaiten/internal/pid1"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
	"github.com/Gthamsrim1/kaiten/internal/shim"
	"github.com/Gthamsrim1/kaiten/internal/trash"
)

var version = "0.9.1"

var commands = map[string]func([]string){
	"run": cmdRun, "create": cmdCreate, "start": cmdStart, "stop": cmdStop,
	"restart": cmdRestart, "kill": cmdKill, "rm": cmdRm, "ps": cmdPs, "logs": cmdLogs,
	"exec": cmdExec, "inspect": cmdInspect, "wait": cmdWait, "pause": cmdPause,
	"unpause": cmdUnpause, "rename": cmdRename, "port": cmdPort, "top": cmdTop,
	"stats": cmdStats, "cp": cmdCp, "export": cmdExport,
	"pull": cmdPull, "images": cmdImages, "rmi": cmdRmi, "tag": cmdTag, "import": cmdImport,
	"login": cmdLogin, "logout": cmdLogout, "save": cmdSave, "load": cmdLoad,
	"push": cmdPush, "commit": cmdCommit, "build": cmdBuild, "up": cmdUp, "down": cmdDown,
	"volume": cmdVolume, "network": cmdNetwork, "system": cmdSystem, "info": cmdInfo,
	"why": cmdWhy, "debug": cmdDebug, "attach": cmdAttach, "update": cmdUpdate, "history": cmdHistory, "diff": cmdDiff,
	"doctor": cmdDoctor, "undo": cmdUndo, "self-update": cmdSelfUpdate, "generate": cmdGenerate, "builder": cmdBuilder,
	"vfs":     cmdVFS,
	"events":  cmdEvents,
	"version": cmdVersion,
	"image": func(args []string) {
		sub := map[string]func([]string){"ls": cmdImages, "df": cmdImagesDF, "pull": cmdPull, "rm": cmdRmi,
			"tag": cmdTag, "prune": cmdImagePrune, "inspect": cmdInspect, "import": cmdImport,
			"save": cmdSave, "load": cmdLoad, "push": cmdPush, "history": cmdHistory}
		dispatch(sub, args)
	},
}

func init() {
	commands["container"] = func(args []string) {
		sub := map[string]func([]string){"ls": cmdPs, "prune": containerPrune}
		for k, v := range commands {
			if _, ok := sub[k]; !ok {
				sub[k] = v
			}
		}
		dispatch(sub, args)
	}
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case runtime.ShimCommand:
		os.Exit(shim.Main(os.Args[2]))
	case lazy.FillCommand:
		if len(os.Args) < 4 {
			os.Exit(2)
		}
		os.Exit(lazy.Main(os.Args[2], os.Args[3]))
	case runtime.InitCommand:
		err := pid1.Main(os.Args[2])
		if _, werr := os.NewFile(pid1.ExecFD, "exec").WriteString(err.Error()); werr != nil {
			fmt.Fprintln(os.Stderr, "kaiten:", err)
		}
		os.Exit(127)
	case runtime.PodCommand:
		if runtime.PodMain() != nil {
			os.Exit(1)
		}
		return
	case pid1.ExecCommand:
		err := pid1.ExecMain()
		fmt.Fprintln(os.Stderr, "kaiten:", err)
		if errors.Is(err, exec.ErrNotFound) {
			os.Exit(127)
		}
		os.Exit(126)
	case cpCommand, cpStoppedCommand:
		if err := cpMain(os.Args[1], os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "kaiten:", err)
			os.Exit(1)
		}
		return
	case runtime.NSCommand:
		if runtime.NSMain(os.Args[2:]) != nil {
			os.Exit(1)
		}
		return
	}
	home.Protect()
	if os.Args[1] != "undo" {
		trash.Expire()
	}
	dispatch(commands, os.Args[1:])
}

func dispatch(table map[string]func([]string), args []string) {
	if len(args) == 0 {
		usage()
	}
	if fn, ok := table[args[0]]; ok {
		fn(args[1:])
		return
	}
	fmt.Fprintf(os.Stderr, "kaiten: unknown command %q\n\n", args[0])
	usage()
}

func lookPathOK(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func usage() {
	fmt.Fprint(os.Stderr, accent(banner)+`
  run a container                kaiten run [-d] [-p 8080:80] IMAGE [CMD]
  bring up a kaiten.yml project  kaiten up [-d]  ·  kaiten down [-v]

  containers   run  create  start  stop  restart  kill  rm  ps  logs  exec
               inspect  wait  pause  unpause  top  stats  cp  rename  port  export
               attach  update  diff  why  debug
  images       pull  push  images  rmi  tag  build  import  save  load  commit
               history                 builder prune
  projects     build  up  down                         (kaiten.yml or a Dockerfile)
  system       volume  network  system df|prune|info|check|boot|service  login  logout  vfs  version
               undo  events  doctor  self-update  generate systemd

  kaiten COMMAND --help shows the options of a command.
`)
	os.Exit(1)
}
