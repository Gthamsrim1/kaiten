# ADR 0002: Detach and pulls tab for attached containers

Status: accepted (v0.7.0)

## Context

With lazy pulls an image keeps downloading after its container starts, and users want to see that progress without leaving the container's output. Attached `kaiten run` also had no way to detach and leave the container running. The shim wrote the container's output directly to the terminal it inherited, so the CLI could neither pause that output nor let go of it.

## Decision

When stdin and stdout are both terminals (and `KAITEN_NO_KEYS` is unset), `kaiten run` without `-d` attaches through the CLI:

- The shim gets pipes for stdin, stdout and stderr, and one end of a socketpair as a control channel (fd 5, named by `KAITEN_CONTROL`). It writes to the pipes through a writer that ignores the first write error and can be switched off, ignores `SIGPIPE`, and reads the terminal size from `/dev/tty` for `-t` containers.
- The CLI copies the pipes to the terminal and reads keys. Without `-i`, the terminal is in cbreak mode and `w` and `d` are keys by themselves. With `-i` every byte goes to the container except after Ctrl-P: Ctrl-P `w` and Ctrl-P `d`, while Ctrl-P Ctrl-P sends one Ctrl-P.
- `w` opens the pulls tab on the alternate screen, redrawn every 250 ms from the background pull status files. The container's output is held, up to 4 MB, and written out when the tab closes (`w`, `q` or Esc).
- `d` sends `d` on the control channel. The shim stops writing to the terminal, calls `setsid` so the terminal's hangup no longer reaches it, keeps the container's stdin open, and acknowledges. The CLI then restores the terminal and exits 0. If the CLI disappears without a message, the shim treats the closed control channel as a detach.

`kaiten up` without `-d` already follows logs from the CLI, so it uses the same keys and tab: `d` stops following and leaves the services running.

Without a terminal, for example in scripts, pipes and benchmarks, nothing changes: the shim inherits the CLI's stdio as before.

## Alternatives considered

- **An attach socket in the shim** (Docker's model). It would support `kaiten attach` later, but needs a listener and protocol per container. The pipes and socketpair cover detach without either.
- **Follow the log file instead of attaching.** That loses the pty for `-t`, stdin for `-i` and the ordering of stdout against stderr.

## Consequences

- Detached containers keep running exactly as if started with `-d`. Reattaching is not supported yet; `kaiten logs -f` shows their output.
- In the plain `-i` case (no `-t`) the terminal stays in line mode, so Ctrl-P `d` takes effect after Enter.
