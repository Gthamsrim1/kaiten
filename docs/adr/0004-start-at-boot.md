# ADR 0004: Starting containers at boot

Status: accepted

## Context

kaiten has no daemon. Each container has a shim that applies its restart policy, and the shims end with the machine, so `--restart always` did not survive a reboot. `kaiten system boot` and a systemd unit existed, but users had to find, install and enable them, and turn on lingering, by hand.

During a shutdown systemd sends SIGTERM to every process of a container's scope. The shim took the container's exit for a crash and restarted it, which held up the shutdown until systemd's 90 second timeout.

## Decision

- `kaiten system boot --enable` writes `kaiten-boot.service` to the user's systemd directory, enables it, and turns on lingering so that the user manager starts at boot without a login. `--disable` removes the unit and leaves lingering alone, because other services may rely on it.
- The unit is a oneshot that runs `kaiten system boot`. It uses `KillMode=process`, because network helpers started by it stay in its cgroup and must outlive the command.
- `system boot` starts `always` containers, and `unless-stopped` ones the user had not stopped. It skips containers that were created but never started, and waits up to 30 seconds for a default route, because the user manager cannot order itself after the system's network target.
- On SIGTERM the shim waits for its container to exit, records it as exited and does not restart it. It does not mark it as stopped by the user, so `unless-stopped` containers start again at the next boot. The scope's stop timeout is the container's own stop timeout plus 5 seconds.
- kaiten does not enable this by itself. The first container created with such a policy prints one hint.

## Alternatives considered

- **One systemd unit per container.** `kaiten generate systemd NAME` still prints one for those who want it, but units would have to follow every create, rename and remove.
- **Enabling it on the first `--restart always`.** It matches Docker without a step, but changes the user's systemd configuration and lingering as a side effect of `run`.
- **A system-wide service.** It needs root, and one unit per user anyway.

## Consequences

- Systems without a systemd user session have to run `kaiten system boot` from cron or their own init.
- Containers start in the order they were created. Dependencies between a project's services (`after`, `depends_on`) are not waited for at boot.
