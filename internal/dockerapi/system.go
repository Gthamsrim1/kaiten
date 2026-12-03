// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dockerapi

import (
	"net/http"
	"os"
	goruntime "runtime"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"golang.org/x/sys/unix"
)

func kernel() string {
	var u unix.Utsname
	if unix.Uname(&u) != nil {
		return ""
	}
	return unix.ByteSliceToString(u.Release[:])
}

func (s *Server) version(w http.ResponseWriter) {
	reply(w, http.StatusOK, map[string]any{
		"Platform":   map[string]string{"Name": "kaiten"},
		"Components": []map[string]any{{"Name": "Engine", "Version": s.Version, "Details": map[string]string{"ApiVersion": APIVersion}}},
		"Version":    s.Version, "ApiVersion": APIVersion, "MinAPIVersion": "1.24",
		"GoVersion": goruntime.Version(), "Os": "linux", "Arch": goruntime.GOARCH, "KernelVersion": kernel(),
	})
}

func (s *Server) info(w http.ResponseWriter) {
	list, _ := container.List()
	counts := map[container.Status]int{}
	for _, c := range list {
		counts[c.State.Status]++
	}
	imgs, _ := image.List()
	var mem unix.Sysinfo_t
	unix.Sysinfo(&mem)
	host, _ := os.Hostname()
	reply(w, http.StatusOK, map[string]any{
		"ID": "kaiten", "Name": host, "ServerVersion": s.Version, "Driver": "kaiten",
		"Containers": len(list), "ContainersRunning": counts[container.Running], "ContainersPaused": counts[container.Paused],
		"ContainersStopped": len(list) - counts[container.Running] - counts[container.Paused], "Images": len(imgs),
		"OperatingSystem": "linux", "OSType": "linux", "Architecture": goruntime.GOARCH, "NCPU": goruntime.NumCPU(),
		"MemTotal": int64(mem.Totalram) * int64(mem.Unit), "KernelVersion": kernel(), "DockerRootDir": home.Path(),
		"SecurityOptions": []string{"name=seccomp,profile=builtin", "name=rootless", "name=cgroupns"},
		"CgroupDriver":    "systemd", "CgroupVersion": "2", "LoggingDriver": "json-file",
	})
}
