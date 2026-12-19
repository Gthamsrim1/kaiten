// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package home

import (
	"encoding/json"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func Dir() string {
	if d := os.Getenv("KAITEN_ROOT"); d != "" {
		return d
	}
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "kaiten")
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".local", "share", "kaiten")
}

func Protect() {
	info, err := os.Stat(Dir())
	if err != nil {
		os.MkdirAll(Dir(), 0o700)
	} else if info.Mode().Perm()&0o077 != 0 {
		os.Chmod(Dir(), 0o700)
	}
}

func Path(parts ...string) string {
	return filepath.Join(append([]string{Dir()}, parts...)...)
}

func Lock(name string) (unlock func(), err error) { return lock(name, unix.LOCK_EX) }

func RLock(name string) (unlock func(), err error) { return lock(name, unix.LOCK_SH) }

func lock(name string, how int) (unlock func(), err error) {
	if err := os.MkdirAll(Path("locks"), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(Path("locks", name), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), how); err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil
}

func ReadJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func WriteJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return WriteFile(path, data, 0o644)
}

func WriteFile(path string, data []byte, perm os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(f.Name(), perm)
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}
