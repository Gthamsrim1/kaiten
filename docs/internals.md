# How Kaiten works

The runtime, the security model, crash safety and the source layout. The decisions behind them are in [adr/](adr), and [principles.md](principles.md) covers the rules the project follows.

## Running a container

```
kaiten run (your user)
 └─ shim: new user + mount namespace, root inside, your uid outside
     ├─ FUSE: image tree served read-only from the chunk store
     ├─ overlayfs: FUSE lower + per-container upper dir (writes)
     ├─ /dev, volumes, /etc/hosts|hostname|resolv.conf
     └─ pid 1: new pid/uts/ipc/net/cgroup namespaces, /proc, /sys,
        masked paths, pivot_root, capability drop, seccomp, user switch, exec
```

- Images started lazily are served by the same FUSE filesystem: missing chunks are fetched from the registry in ranges, checked, and kept in a staging file until the background fill moves the layer into the chunk store.
- The shim records state, writes logs and applies restart policies. With no daemon, `--restart` applies while the shim lives; after a reboot, `kaiten system boot` starts the containers again ([how to enable it](usage.md#starting-containers-at-boot)). When systemd shuts the machine down, the shim stops its container and does not restart it.
- `exec` joins the container's user and pid namespaces with nsenter; a kaiten helper joins the rest, applies the container's capabilities and seccomp filter, switches user and execs the command.
- pasta provides rootless networking and port publishing.
- Limits come from a delegated systemd user scope per container.

## Security

- **Rootless.** Root in a container is your own uid outside it; other uids come from your `/etc/subuid` range.
- **Docker's defaults.** Containers get Docker's default capability set and Docker's default seccomp profile (embedded from [moby/profiles](https://github.com/moby/profiles), compiled to BPF at start), and masked and read-only paths in `/proc` and `/sys` like Docker's. Syscalls newer than the profile's table return `ENOSYS`, so libc falls back instead of failing.
- **`--security-opt`** accepts `seccomp=unconfined`, `seccomp=PROFILE.json` (Docker's format) and `no-new-privileges`. `--privileged` keeps every capability and disables seccomp, as in Docker.
- **`exec` is confined like the container**: same capabilities, seccomp filter and namespaces.
- **Host services on loopback are out of reach.** A container cannot connect to what listens on the host's `127.0.0.1`, unless it is run with `--add-host NAME:host-gateway` or `--network host`.
- **Downloads are checked.** Manifests, configs and layers must match the digests that name them. Content is shared between images only under a digest kaiten computed itself, so one image cannot replace files or layers of another. An unreadable `registries.json` stops pulls instead of turning off `verify`.
- **`kaiten cp` and mounts stay inside the container.** Symlinks in an image or container resolve within it, never on the host.
- **Private data.** The data directory is readable only by you (mode 0700), because it holds container environments and files.
- **Runtime binary hidden.** While kaiten's own binary runs inside a container (pid 1 before exec, `--init`, the exec helper) it is non-dumpable, so container root cannot open it through `/proc/PID/exe` (the CVE-2019-5736 pattern), and no file descriptors other than stdio reach the container's command (CVE-2024-21626).

## Crash safety

New chunks are written to temporary files and flushed to disk together (one `syncfs` per layer) before they are renamed into place, and metadata is fsynced before its rename, so a crash or power loss leaves either the old file or the complete new one. Reads check each chunk's length and, for compressed chunks, zstd's checksum. `kaiten system check` verifies every chunk's SHA-256 plus every layer, image and tag; `--sample 5` checks a random 5% of chunks for a quick check of a large store; `--repair` removes what is damaged, after which pulling the affected images again restores them.

## Project structure

```
cmd/kaiten       CLI
cmd/kaitenfs     mount a versioned KaitenFS repository
internal/
    cas/         compressed content-addressed chunk store
    fsck/        system check: verify and repair the image store
    seccomp/     Docker-format seccomp profiles compiled to BPF
    chunk/       content-defined chunking
    layer/       OCI layer <-> entries, layer merging, whiteouts
    image/       image metadata, tags, GC, docker-archive, OCI config
    registry/    OCI distribution client (pull, push, auth)
    lazy/        on-demand reads of zstd:chunked layers and the background fill
    console/     attached run: detach and the pulls tab
    zstdchunked/ writes zstd:chunked layers for push
    rofs/        read-only FUSE filesystem over an image
    container/   container definitions and state
    runtime/     user namespaces, id mapping, pods, exec, signals
    shim/        per-container supervisor and root filesystem setup
    pid1/        in-container init: mounts, pivot_root, caps, user
    project/     kaiten.yml
    build/       image builder and Dockerfile translation
    stack/       running kaiten.yml services
    tree/ persist/ content/ mountfs/  versioned KaitenFS (kaiten vfs)
```

The original versioned filesystem commands now live under `kaiten vfs snapshots|log|checkout|gc|import`.

## Testing

```bash
go test ./...           # unit, namespace and end-to-end tests
go test -race ./...
go test -fuzz FuzzFromTar ./internal/layer   # hostile tar headers
```

- **Namespace tests**: tests that need to be root for mounts (FUSE, overlayfs, devpts, capabilities, `pivot_root`) re-run themselves inside `unshare -Urm` through `internal/nstest`, so no real root is needed.
- **End-to-end tests**: `tests/e2e` builds the binary and drives the CLI against a temporary store. The test image is imported from the repository's `rootfs/`, or from the host's busybox, so no network is needed.
- **Skips**: tests skip when user namespaces are unavailable; multi-user tests also skip without `uidmap`.
- **Registry tests** use an in-process fake registry.
