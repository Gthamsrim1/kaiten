// Copyright (c) 2026 Gautham Sriram All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package diagnose

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"github.com/Gthamsrim1/kaiten/internal/container"
	"github.com/Gthamsrim1/kaiten/internal/progress"
)

type Facts struct {
	Container *container.Container
	Stopped   bool
	Tail      []string
}

type Report struct {
	Cause string
	Fix   string
}

func Explain(f Facts) Report {
	c := f.Container
	switch s := c.State; s.Status {
	case container.Created:
		return Report{"It was created but never started.", "kaiten start " + c.Name}
	case container.Paused:
		return Report{"It is paused, so its processes are frozen.", "kaiten unpause " + c.Name}
	case container.Running:
		return running(c)
	}
	if c.State.Error != "" {
		return startError(c)
	}
	code := c.State.ExitCode
	switch {
	case c.State.OOMKilled && code == 137:
		return outOfMemory(c)
	case f.Stopped:
		return stopped(c)
	case code == 0:
		return finished(c)
	case code > 128 && code < 128+65:
		return signalled(f, syscall.Signal(code-128))
	}
	r := Report{Cause: fmt.Sprintf("Its main process, %s, ended with error code %d.", command(c), code)}
	if code == 126 || code == 127 {
		r.Cause = map[int]string{126: "A command in it was found but could not be run.", 127: "A command in it does not exist in the image."}[code]
		r.Fix = "check the command's path, and that it is executable"
	}
	if c.State.OOMKilled {
		r = outOfMemory(c)
		r.Cause = "One of its processes was killed for using too much memory, and then it ended with error code " + fmt.Sprint(code) + "."
	} else if hint, ok := fromLog(f.Tail); ok {
		r = Report{r.Cause + " " + hint.Cause, hint.Fix}
	}
	return r
}

func running(c *container.Container) Report {
	if h := c.State.Health; h != nil && h.Status == container.Unhealthy {
		r := Report{Cause: fmt.Sprintf("It is running, but its health check failed %d times in a row.", h.FailingStreak)}
		if len(h.Log) > 0 {
			last := h.Log[len(h.Log)-1]
			r.Cause += fmt.Sprintf(" The last check returned %d: %s", last.ExitCode, strings.TrimSpace(last.Output))
		}
		return r
	}
	if c.State.Restarts > 0 {
		return Report{fmt.Sprintf("It is running, after %d restarts.", c.State.Restarts), "kaiten logs -t " + c.Name + " shows when each run ended"}
	}
	return Report{Cause: "It is running normally."}
}

func outOfMemory(c *container.Container) Report {
	if c.Config.Memory <= 0 {
		return Report{"It was killed because the computer ran out of memory.", "set a limit for the containers that use the most: kaiten stats, then kaiten update -m SIZE NAME"}
	}
	return Report{"It used more than its memory limit of " + size(c.Config.Memory) + " and was killed.",
		fmt.Sprintf("kaiten update -m %dm %s, then kaiten start %s", max(2*c.Config.Memory>>20, 1), c.Name, c.Name)}
}

func size(n int64) string {
	if n >= 1<<20 && n%(1<<20) == 0 {
		return fmt.Sprintf("%dm", n>>20)
	}
	return progress.Human(n)
}

func stopped(c *container.Container) Report {
	if c.State.ExitCode == 137 && c.Config.StopTimeout > 0 {
		return Report{fmt.Sprintf("You stopped it. It did not react to the stop signal, so it was killed, after up to %d seconds.", c.Config.StopTimeout),
			"if it should shut down cleanly, run it with --init, or give it longer with --stop-timeout"}
	}
	return Report{"You stopped it.", "kaiten start " + c.Name}
}

func finished(c *container.Container) Report {
	r := Report{Cause: "Its main process, " + command(c) + ", finished without an error. A container stops when its main process ends."}
	if len(c.Config.Cmd) == 1 && shells[filepath.Base(c.Config.Cmd[0])] && !(c.Config.Tty && c.Config.Interactive) {
		r.Fix = "a shell ends at once when it has no input: run it with -it"
	}
	return r
}

var shells = map[string]bool{"sh": true, "bash": true, "ash": true, "dash": true, "zsh": true}

func signalled(f Facts, sig syscall.Signal) Report {
	switch sig {
	case syscall.SIGKILL:
		return Report{Cause: "It was killed by SIGKILL. That was not its memory limit, so something outside it sent the signal, or a process in it did."}
	case syscall.SIGSEGV, syscall.SIGABRT, syscall.SIGBUS, syscall.SIGFPE:
		return Report{Cause: fmt.Sprintf("It crashed (%s). This is a bug in the program or one of its libraries.", sig)}
	case syscall.SIGILL:
		return Report{Cause: "It used an instruction this processor does not have.", Fix: "use an image built for an older processor"}
	case syscall.SIGSYS:
		return Report{Cause: "It made a system call that the seccomp profile forbids.", Fix: "allow the call with --security-opt seccomp=PROFILE.json"}
	}
	r := Report{Cause: fmt.Sprintf("It was ended by a signal (%s).", sig)}
	if hint, ok := fromLog(f.Tail); ok {
		r = Report{r.Cause + " " + hint.Cause, hint.Fix}
	}
	return r
}

func startError(c *container.Container) Report {
	r := Report{Cause: "It could not start: " + c.State.Error + "."}
	for _, h := range [][2]string{
		{"supervisor (shim) died", "this happens after a reboot, or when all kaiten processes are killed: kaiten start " + c.Name},
		{"executable file not found", "check the command and the image's PATH"},
		{"exec format error", "the program is for another processor type, or it is a script without a #! line"},
		{"working directory", "check -w or WORKDIR"},
		{"permission denied", "make the command executable, for example with COPY --chmod=755"},
		{"unable to find user", "check -u or USER: the name must be in the image's /etc/passwd"},
	} {
		if strings.Contains(c.State.Error, h[0]) {
			r.Fix = h[1]
			break
		}
	}
	return r
}

func command(c *container.Container) string {
	if len(c.Config.Cmd) == 0 {
		return "the command"
	}
	return filepath.Base(c.Config.Cmd[0])
}

var logHints = []struct {
	match *regexp.Regexp
	Report
}{
	{regexp.MustCompile(`(?i)EADDRINUSE|address already in use`), Report{"Its log says the port it listens on is taken.", "in a project, services share one network: give each its own port"}},
	{regexp.MustCompile(`(?i)ENOSPC|no space left on device`), Report{"Its log says the disk is full.", "kaiten system df"}},
	{regexp.MustCompile(`(?i)EROFS|read-only file system`), Report{"Its log says it tried to write to a read-only file system.", "mount a volume or a --tmpfs at that path"}},
	{regexp.MustCompile(`(?i)EACCES|permission denied`), Report{"Its log says it was denied access to a file.", "check who owns the mounted files, and the user it runs as (-u)"}},
	{regexp.MustCompile(`(?i)ENOTFOUND|EAI_AGAIN|name or service not known|no such host|temporary failure in name resolution|could not translate host name`), Report{"Its log says it could not find a host by name.", "containers find each other by name only in the same project or kaiten network"}},
	{regexp.MustCompile(`(?i)ECONNREFUSED|connection refused`), Report{"Its log says a service it needs refused the connection.", "that service may not be ready yet: wait for it with depends_on and a health check"}},
	{regexp.MustCompile(`(?i)ModuleNotFoundError|cannot find module|no module named`), Report{"Its log says a library is missing from the image.", "install it in the Dockerfile and build again"}},
}

func fromLog(tail []string) (Report, bool) {
	for i := len(tail) - 1; i >= 0; i-- {
		for _, h := range logHints {
			if h.match.MatchString(tail[i]) {
				return h.Report, true
			}
		}
	}
	return Report{}, false
}
