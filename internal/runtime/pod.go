// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/home"
	"github.com/Gthamsrim1/kaiten/internal/image"
	"github.com/Gthamsrim1/kaiten/internal/nameserver"
	"github.com/Gthamsrim1/kaiten/internal/network"
	"github.com/Gthamsrim1/kaiten/internal/pid1"
)

type Pod struct {
	Name  string
	Pid   int
	Full  bool
	Ports []container.Port

	HostGateway bool `json:",omitempty"`
}

const PodCommand = "__pod"

func podPath(name string) string { return home.Path("pods", name+".json") }

func LoadPod(name string) (*Pod, error) {
	var p Pod
	if err := home.ReadJSON(podPath(name), &p); err != nil {
		return nil, fmt.Errorf("pod %s: %w", name, err)
	}
	if !container.Alive(p.Pid, PodCommand+"\x00"+name+"\x00") {
		os.Remove(podPath(name))
		return nil, fmt.Errorf("pod %s is not running", name)
	}
	return &p, nil
}

func CreatePod(name string, ports []container.Port, net string, hostGateway bool) (*Pod, error) {
	if p, err := LoadPod(name); err == nil {
		return p, nil
	}
	cmd := exec.Command("/proc/self/exe", PodCommand, name)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Cloneflags: syscall.CLONE_NEWNET}
	ready, err := spawn(cmd, nil)
	if err != nil {
		return nil, err
	}
	if err := awaitReady(ready); err != nil {
		return nil, err
	}
	p := &Pod{Name: name, Pid: cmd.Process.Pid, Ports: ports, HostGateway: hostGateway}
	setgroups, _ := os.ReadFile(fmt.Sprintf("/proc/%d/setgroups", p.Pid))
	p.Full = string(setgroups) != "deny\n"
	cmd.Process.Release()

	if net == "pasta" {
		os.MkdirAll(home.Path("pods"), 0o755)
		if err := StartPasta(p.Pid, ports, true, hostGateway, pastaPidPath(name)); err != nil {
			syscall.Kill(p.Pid, syscall.SIGKILL)
			return nil, err
		}
	}
	return p, home.WriteJSON(podPath(name), p)
}

func pastaPidPath(name string) string { return home.Path("pods", name+".pasta.pid") }

func RemovePod(name string) {
	if p, err := LoadPod(name); err == nil {
		syscall.Kill(p.Pid, syscall.SIGTERM)
	}
	stopPasta(name)
	os.Remove(podPath(name))
}

func pastaPid(name string) int { return pastaPidAt(pastaPidPath(name)) }

func pastaPidAt(file string) int {
	data, err := os.ReadFile(file)
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return 0
	}
	if comm, _ := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid)); !strings.HasPrefix(string(comm), "pasta") {
		return 0
	}
	if exited(pid) {
		return 0
	}
	return pid
}

func exited(pid int) bool {
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return true
	}
	i := strings.LastIndexByte(string(stat), ')')
	return i < 0 || i+2 >= len(stat) || stat[i+2] == 'Z' || stat[i+2] == 'X'
}

func stopPasta(name string) { StopPasta(pastaPidPath(name)) }

func StopPasta(pidFile string) {
	if pid := pastaPidAt(pidFile); pid > 0 {
		syscall.Kill(pid, syscall.SIGTERM)
		for i := 0; i < 50 && !exited(pid); i++ {
			time.Sleep(20 * time.Millisecond)
		}
	}
	os.Remove(pidFile)
}

func RepairPod(p *Pod, ports []container.Port, hostGateway bool) (string, error) {
	why := ""
	switch {
	case pastaPid(p.Name) == 0:
		why = "network restarted"
	case !slices.Equal(p.Ports, ports):
		why = "ports updated"
	case p.HostGateway != hostGateway:
		why = "host access updated"
	default:
		return "", nil
	}
	stopPasta(p.Name)
	if err := StartPasta(p.Pid, ports, true, hostGateway, pastaPidPath(p.Name)); err != nil {
		return "", err
	}
	p.Ports, p.HostGateway = ports, hostGateway
	return why, home.WriteJSON(podPath(p.Name), p)
}

func StopPodNetwork(p *Pod) error {
	stopPasta(p.Name)
	if p.Ports == nil {
		return nil
	}
	p.Ports = nil
	return home.WriteJSON(podPath(p.Name), p)
}

func PodMain() error {
	_, status, err := ChildReady()
	if err != nil {
		return err
	}
	if err := pid1.LoopbackUp(); err != nil {
		fmt.Fprintln(status, err)
		return err
	}
	if len(os.Args) > 2 && os.Args[2] == network.Pod {
		err := os.WriteFile("/proc/sys/net/ipv4/ip_forward", []byte("0"), 0)
		if err == nil {
			err = nameserver.Serve()
		}
		if err != nil {
			fmt.Fprintln(status, err)
			return err
		}
	}
	fmt.Fprintln(status, "ok")
	status.Close()
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGTERM, syscall.SIGINT)
	<-sigs
	return nil
}

func startInPod(cmd *exec.Cmd, c *container.Container) (*os.File, error) {
	p, err := LoadPod(c.Config.Pod)
	if err != nil {
		return nil, err
	}
	if c.Config.Network == "pod" {
		_, noPasta := os.Stat(pastaPidPath(p.Name))
		if err := image.CompleteBeforeJoin(c.Config.ImageID, noPasta == nil); err != nil {
			return nil, err
		}
	}
	return startJoined(cmd, c, p.Pid, p.Full, c.Config.Network == "pod")
}

func startJoined(cmd *exec.Cmd, c *container.Container, target int, full, joinNet bool) (*os.File, error) {
	readyR, readyW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer readyW.Close()
	devnull, _ := os.Open(os.DevNull)
	defer devnull.Close()

	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	nsenter, err := exec.LookPath("nsenter")
	if err != nil {
		return nil, err
	}
	cmd.Path = nsenter
	ns := []string{"nsenter", "--target", strconv.Itoa(target), "--user"}
	if joinNet {
		ns = append(ns, "--net")
	}
	cmd.Args = append(append(ns, "--preserve-credentials", "--", "unshare", "--mount", "--propagation", "private", self),
		cmd.Args[1:]...)
	cmd.Env = append(cmd.Environ(), mappedEnv+"="+map[bool]string{true: "1", false: "0"}[full])
	cmd.ExtraFiles = append([]*os.File{devnull, readyW}, cmd.ExtraFiles...)
	if err := cmd.Start(); err != nil {
		readyR.Close()
		return nil, err
	}
	if err := joinScope(c, cmd.Process.Pid); err != nil {
		cmd.Process.Kill()
		readyR.Close()
		return nil, err
	}
	return readyR, nil
}
