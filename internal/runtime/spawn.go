// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package runtime

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

const (
	ShimCommand = "__shim"
	InitCommand = "__init"
	NSCommand   = "__ns"
)

const (
	mappingFD = 3
	readyFD   = 4
)

func spawn(cmd *exec.Cmd, beforeRelease func(pid int) error) (ready *os.File, err error) {
	mapR, mapW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	readyR, readyW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer mapR.Close()
	defer readyW.Close()
	defer mapW.Close()

	cmd.ExtraFiles = append([]*os.File{mapR, readyW}, cmd.ExtraFiles...)
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Cloneflags |= syscall.CLONE_NEWUSER | syscall.CLONE_NEWNS

	if err := cmd.Start(); err != nil {
		readyR.Close()
		return nil, err
	}

	full, err := mapIDs(cmd.Process.Pid)
	if err == nil && beforeRelease != nil {
		err = beforeRelease(cmd.Process.Pid)
	}
	if err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		readyR.Close()
		return nil, err
	}

	flag := []byte{'0'}
	if full {
		flag[0] = '1'
	}
	mapW.Write(flag)
	return readyR, nil
}

func awaitReady(ready *os.File) error {
	defer ready.Close()
	line, err := bufio.NewReader(ready).ReadString('\n')
	line = strings.TrimSpace(line)
	switch {
	case line == "ok":
		return nil
	case line != "":
		return errors.New(line)
	case err == io.EOF:
		return errors.New("container process exited during setup")
	}
	return err
}

const mappedEnv = "KAITEN_MAPPED"

func ChildReady() (full bool, status *os.File, err error) {
	if v, ok := os.LookupEnv(mappedEnv); ok {
		os.Unsetenv(mappedEnv)
		return v == "1", os.NewFile(readyFD, "ready"), nil
	}

	m := os.NewFile(mappingFD, "mapping")
	var b [1]byte
	_, err = io.ReadFull(m, b[:])
	m.Close()
	if err != nil {
		return false, nil, errors.New("id mapping was not completed")
	}
	env := append(os.Environ(), mappedEnv+"="+string(b[0]))
	return false, nil, syscall.Exec("/proc/self/exe", os.Args, env)
}
