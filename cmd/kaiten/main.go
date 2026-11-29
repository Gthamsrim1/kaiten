// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/Gthamsrim1/kaiten/internal/pid1"
	"github.com/Gthamsrim1/kaiten/internal/runtime"
	"github.com/Gthamsrim1/kaiten/internal/shim"
)

const version = "0.2.2"

var commands = map[string]func([]string){
	"run": cmdRun, "create": cmdCreate, "start": cmdStart, "stop": cmdStop,
	"restart": cmdRestart, "kill": cmdKill, "rm": cmdRm, "ps": cmdPs, "logs": cmdLogs,
	"exec": cmdExec, "inspect": cmdInspect, "wait": cmdWait, "pause": cmdPause,
	"unpause": cmdUnpause, "rename": cmdRename, "port": cmdPort, "top": cmdTop,
	"stats": cmdStats, "cp": cmdCp,
	"pull": cmdPull, "images": cmdImages, "rmi": cmdRmi, "tag": cmdTag, "import": cmdImport,
	"login": cmdLogin, "logout": cmdLogout, "save": cmdSave, "load": cmdLoad,
	"push": cmdPush, "commit": cmdCommit, "build": cmdBuild, "up": cmdUp, "down": cmdDown,
	"volume": cmdVolume, "system": cmdSystem, "info": func([]string) { cmdInfo() },
	"vfs":     cmdVFS,
	"version": func([]string) { fmt.Println("kaiten", version) },
	"image": func(args []string) {
		sub := map[string]func([]string){"ls": cmdImages, "pull": cmdPull, "rm": cmdRmi,
			"tag": cmdTag, "prune": cmdImagePrune, "inspect": cmdInspect, "import": cmdImport,
			"save": cmdSave, "load": cmdLoad, "push": cmdPush}
		dispatch(sub, args)
	},
}

func init() {
	commands["container"] = func(args []string) {
		sub := map[string]func([]string){"ls": cmdPs, "prune": func(a []string) { cmdSystem(append([]string{"prune"}, a...)) }}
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
	case "__cp":
		if err := cpMain(os.Args[2:]); err != nil {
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
	fmt.Fprint(os.Stderr, `Usage: kaiten COMMAND [OPTIONS]

A daemonless, rootless container engine for docker images.

Containers:
  run        Create and start a container      create   Create a container
  start      Start containers                  stop     Stop containers
  restart    Restart containers                kill     Signal containers
  rm         Remove containers                 ps       List containers
  logs       Show container output             exec     Run a command in a container
  inspect    Show low-level details            wait     Wait for containers to exit
  pause      Freeze containers                 unpause  Thaw containers
  top        List container processes          stats    Show resource usage
  cp         Copy files to/from a container    rename   Rename a container
  port       List published ports

Images:
  pull       Pull an image                     images   List images
  rmi        Remove images                     tag      Tag an image
  import     Create an image from a rootfs     image    Manage images (ls, prune, ...)
  push       Push an image to a registry       commit   Create an image from a container
  save       Write images to a tar archive     load     Load images from a tar archive
  login      Save registry credentials         logout   Remove registry credentials

Projects (kaiten.yml):
  build      Build images (or a Dockerfile)    up       Build and start services
  down       Stop and remove services

System:
  volume     Manage volumes                    system   df, prune, info
  vfs        Versioned KaitenFS repository     version  Show the version
`)
	os.Exit(1)
}
