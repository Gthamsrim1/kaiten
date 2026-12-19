# Kaiten

[![Made with Go][made-with-go]](https://go.dev)
[![GoDoc Reference](https://pkg.go.dev/badge/github.com/Gthamsrim1/kaiten)](https://pkg.go.dev/github.com/Gthamsrim1/kaiten)
[![License][license-badge]][license-url]
[![GitHub stars](https://img.shields.io/github/stars/Gthamsrim1/kaiten)](https://github.com/Gthamsrim1/kaiten/stargazers)


[license-badge]: https://img.shields.io/badge/license-BSD--3--Clause-blue?style=flat-square
[license-url]: https://github.com/Gthamsrim1/kaiten/blob/main/LICENSE
[made-with-go]: https://img.shields.io/badge/Made%20with-Go-00ADD8?style=flat-square&logo=go&logoColor=white

Kaiten is a daemonless, rootless container engine that runs Docker images. It runs no background service, and it stores images in a deduplicated, compressed chunk store, so the same images take much less disk than in Docker.

It is built for the development loop and for small machines: rebuilds, `exec`, `ps` and `up`/`down` are several times faster than Docker's, and nothing runs in the background. Docker is still faster at the first full read of a large file in a fresh container and at copying a large file up into a container's writable layer, and Podman uses less memory per running container (see below).

> **Project Status:** Beta (v0.9.0)

![Kaiten demo](docs/demo.gif)

```bash
kaiten run -d --name web -p 8080:80 nginx:alpine
kaiten exec -it web sh
kaiten logs -f web
```

## Comparison with other container runtimes

| | Kaiten | Docker | Podman |
|---|---|---|---|
| Install | 12 MB | 265 MB of binaries (dockerd, containerd, runc, CLI, ...) | 113 MB of binaries (podman, conmon, runc, netavark, ...) |
| Idle memory | 0 (no daemon) | ~137 MB (dockerd + containerd) | 0.2 MB (catatonit) |
| Memory per idle container (10 running) | ~5.5 MB | ~18 MB, plus the daemons | 0.3 MB |
| 6 common alpine images on disk | 289 MB | 511 MB | 627 MB |
| Start an image that isn't stored (`node -e 0`, local registry) | 0.86 s (zstd:chunked, lazy), 2.7 s (gzip) | 4.9 s | 4.1 s |
| `run --rm alpine true` | 96 ms | 306 ms | 434 ms |
| `exec` / `ps` | 22 / 6 ms | 169 / 85 ms | 248 / 108 ms |
| Rebuild after a source change | 87–137 ms | 500–634 ms | 2341–2538 ms |
| Change one line of a 200 MB file | +0.3 MB | +200 MB | +200 MB |

Images pushed as zstd:chunked start before they are downloaded: kaiten fetches the files a container reads and completes the image in the background. That also beats nerdctl with the nydus snapshotter, which took 1.0 s for the same `node -e 0`. Docker is faster at the first full read of a large file in a fresh container (a 124 MB file takes 347 ms vs 174 ms in Docker and 253 ms in Podman), because kaiten decompresses image chunks the first time a container reads them. Docker is also faster at copying a large file up into the container's writable layer (appending 1 byte to a 124 MB file takes 315 ms vs 269 ms in Docker).

See [BENCHMARKS.md](BENCHMARKS.md) for the method.

- **Chunk-level deduplication.** Files are split into content-defined chunks and stored by SHA-256, so content shared between *any* images, layers or rebuilds is stored once. Docker only shares byte-identical layers.
- **Compression at rest.** Chunks are stored zstd-compressed when that saves space.
- **No extraction.** A container's image is served read-only over FUSE straight from the chunk store; kernel overlayfs adds a writable layer on top, so writes run at native speed.
- **No daemon.** Each running container has one small supervisor process (~16 MB, similar to containerd-shim); nothing runs when no container does.

## Install

Any Linux distribution, one line:

```bash
curl -fsSL https://raw.githubusercontent.com/Gthamsrim1/kaiten/main/install.sh | bash
```

With a package manager, which also installs the dependencies and keeps kaiten updated:

| | |
|---|---|
| Debian, Ubuntu, Kali, Mint | `curl -fsSL https://gthamsrim1.github.io/kaiten/kaiten.asc \| sudo gpg --dearmor -o /etc/apt/keyrings/kaiten.gpg`<br>`echo "deb [signed-by=/etc/apt/keyrings/kaiten.gpg] https://gthamsrim1.github.io/kaiten/apt stable main" \| sudo tee /etc/apt/sources.list.d/kaiten.list`<br>`sudo apt update && sudo apt install kaiten` |
| Ubuntu PPA | `sudo add-apt-repository ppa:gthamsrim1/kaiten && sudo apt install kaiten` |
| Fedora, RHEL, Rocky, Alma | `sudo curl -fsSL -o /etc/yum.repos.d/kaiten.repo https://gthamsrim1.github.io/kaiten/kaiten.repo && sudo dnf install kaiten` |
| Fedora COPR | `sudo dnf copr enable gthamsrim1/kaiten && sudo dnf install kaiten` |
| Arch, Manjaro | `yay -S kaiten-bin` |
| Alpine | `sudo apk add --allow-untrusted kaiten_*.apk` from the [release page](https://github.com/Gthamsrim1/kaiten/releases) |
| Nix | `nix run github:Gthamsrim1/kaiten -- version` or `nix profile install github:Gthamsrim1/kaiten` |
| Homebrew on Linux | `brew install gthamsrim1/tap/kaiten` |
| mise, eget, ubi | `mise use -g ubi:Gthamsrim1/kaiten`, `eget Gthamsrim1/kaiten` |
| Go | `CGO_ENABLED=0 go install github.com/Gthamsrim1/kaiten/cmd/kaiten@latest` |
| From Docker | `docker run --rm -u $(id -u):$(id -g) -v ~/.local/bin:/out ghcr.io/gthamsrim1/kaiten` |
| GitHub Actions | `- uses: Gthamsrim1/kaiten@v0.9.0` |
| Dev containers | `"features": {"ghcr.io/gthamsrim1/kaiten/kaiten:1": {}}` |

Each release publishes to all of these automatically, except Alpine, which needs the package from the release page until it is accepted into aports. Releases are signed with the key in [packaging/kaiten-release.asc](packaging/kaiten-release.asc). [packaging/README.md](packaging/README.md) covers how they are built and how to package kaiten for a distribution.

After installing, `kaiten doctor` checks everything rootless containers need and prints the command that fixes each problem, and `kaiten self-update` updates a binary installed by the script.

## Requirements

- Linux 5.11+ with user namespaces, FUSE and overlayfs (most distributions)
- `uidmap` (newuidmap/newgidmap) and an entry in `/etc/subuid` and `/etc/subgid`. Without it only root can be mapped, and images that switch users (nginx, postgres, redis) fail.
- `passt` (pasta) for networking and `-p` port publishing. Without it containers use the host network.
- `nsenter` and `unshare` (util-linux), and a systemd user session for `--memory`, `--cpus`, `--pids-limit`, `pause` and `stats`.

To build from source instead:

```bash
sudo apt install uidmap passt
CGO_ENABLED=0 go build -ldflags="-s -w" -o kaiten ./cmd/kaiten   # static binary
```

No root is needed to run anything. Data lives in `~/.local/share/kaiten` (or `$KAITEN_ROOT`).

## Commands

Kaiten follows the Docker CLI, so most commands and flags work unchanged.

| Area | Commands |
|---|---|
| Containers | `run create start stop restart kill rm ps logs exec inspect wait pause unpause top stats cp rename port commit export attach update diff why debug` |
| Images | `pull push images rmi tag import save load login logout images df image prune builder prune history` |
| Projects | `build up down` (from `kaiten.yml` or a Compose file, see below) |
| System | `volume create/ls/rm/inspect/prune/snapshot/snapshots/restore`, `network create/ls/rm/inspect/prune`, `system df/prune/info/check/service/boot`, `undo`, `doctor`, `self-update`, `version` |

`run` supports `-d -i -t --rm --name -e --env-file -v --mount --tmpfs --shm-size -p -P -w -u -h --entrypoint --network (pasta, host, none, container:NAME, NETWORK) --allow-net --dns --add-host --read-only --restart -m --cpus --pids-limit --init --privileged --cap-add --cap-drop --security-opt --device --gpus all --ulimit --sysctl --group-add -l --stop-signal --stop-timeout --pull --log-opt`, and Docker's health check flags `--health-cmd --health-interval --health-timeout --health-start-period --health-retries --no-healthcheck`. `--add-host NAME:host-gateway` resolves to the host.

In a terminal, an attached `run` (no `-d`) and a foreground `up` take two keys: `w` opens a tab showing the images still downloading in the background (`w`, `q` or Esc returns; output in the meantime is held and shown afterwards), and `d` detaches, leaving the container or services running. With `-i` the keys are Ctrl-P `w` and Ctrl-P `d`, so every other key reaches the container. Set `KAITEN_NO_KEYS=1` to turn this off ([ADR 0002](docs/adr/0002-attach-keys.md)).

`kaiten attach CONTAINER` connects to a running container's output, and to its input if it was started with `-i`. With `-it`, Ctrl-P Ctrl-Q detaches. Without a terminal in the container Ctrl-C detaches: it does not stop the container, as it would in Docker. `kaiten update` changes the restart policy, `-m`, `--cpus` and `--pids-limit` of a container without recreating it, and `0` removes a limit.

`-p HOST:CONTAINER` publishes on the host's IPv4 addresses; add `-p [::]:HOST:CONTAINER` for IPv6 (see [Ports and IPv6](docs/kaiten-yml.md#ports-and-ipv6)). `-P` publishes every port the image `EXPOSE`s. With neither, each exposed port is forwarded from `127.0.0.1` on the same port when that port is free, so the container is reachable from this machine but not from the network, much like Docker's bridge address; a port that is already taken is skipped with a note.

`kaiten network create NAME` makes a network that containers join with `run --network NAME`. Containers on the same network reach each other by container name (each gets an address in `10.90.N.0/24`, and the `/etc/hosts` of every member is updated as containers join), can listen on the same ports, and cannot reach containers on other networks. Each still has its own outbound connection and published ports. `network connect` and `disconnect` are not supported yet. Requires `ip` from iproute2.

`ps`, `images`, `volume ls`, `inspect` and `stats` accept Docker's `--format` templates (`table`, `json`, `{{.Names}}`) and `ps`, `images` and `volume ls` accept `--filter` (`name`, `label`, `status`, `health`, `ancestor`, `dangling`, `reference`). Containers with a health check, from the image's `HEALTHCHECK` or `--health-cmd`, are probed for as long as they run and show `(healthy)` or `(unhealthy)` in `ps`.

`kaiten save` writes archives that both `docker load` and OCI tools accept (docker-archive plus an OCI image layout), and `kaiten load` reads `docker save` output or an OCI layout. `kaiten login` stores credentials in Docker's credential helper (`credsStore`, `credHelpers`) when one is configured, and pulls reuse existing `docker login` credentials. Pulls resume interrupted downloads. For `zstd:chunked` layers (as `podman push --compression-format zstd:chunked` writes them) kaiten reads the layer's table of contents and, when at least a quarter of the layer is already stored, downloads only the files it does not have; each file is checked against its digest and the reassembled layer against the image's diff ID, and any mismatch falls back to downloading the whole layer. An image without a linux/amd64 build runs its 386 build (arm64 hosts likewise fall back to arm). Pushes upload layers in parallel, mount layers that already exist in another repository of the registry, and send large layers in chunks. `kaiten push --compression zstd:chunked` writes zstd:chunked layers instead of gzip, so the image starts lazily with kaiten and pulls partially with podman; it needs Docker 23 or newer to pull ([ADR 0003](docs/adr/0003-push-zstd-chunked.md)).

`run`, `create` and `up` start zstd:chunked images without pulling them first. They fetch each layer's table of contents and start the container right away. Files are fetched in ranges as the container reads them, and each chunk is checked against its digest. A detached `kaiten __fill` downloads the rest in the background, checks the layer against the image's diff ID and stores it like a normal pull. `kaiten pull` and the commands that read layer content (`save`, `push`, `build`) finish such an image first, and `rmi` stops its background pull. A service of `up` can't reach a registry on the host's `localhost` from its pod, so an image from one finishes pulling before the service starts; `--network container:NAME` always waits for the whole image. Gzip layers are always pulled before the container starts. See [ADR 0001](docs/adr/0001-lazy-pull.md).

### Disk usage and pruning

`kaiten system df` shows what images, containers, logs, volumes, build cache and unfinished downloads take on disk, and how much of it no container uses. `-v` lists every image, container and volume. `kaiten images df` lists the images only. Images share chunks, so "only here" is the part no other image uses.

`system prune`, `container prune`, `image prune`, `volume prune`, `network prune` and `builder prune` list what they remove and how much it frees, then ask. `-f` removes without asking, which scripts need, and `--dry-run` only shows the list.

### Finding out what went wrong

`kaiten why NAME` says in plain words why a container stopped, or why it is unhealthy: the exit code or signal, whether it ran out of memory, whether you stopped it, hints from its log, and what to try next.

`kaiten debug NAME` opens a shell with tools inside a running container that has none, such as a distroless image. The shell sees the container's processes and network, and its files are in `/target`. The tools come from `alpine`, or from another image with `--image`, and install with `apk add` without touching the container. Changes under `/target` do change the container's files.

### Volume snapshots

`kaiten volume snapshot VOLUME [NAME]` saves the data in a volume, for example before a database migration, and `kaiten volume restore VOLUME@NAME` puts it back (without `@NAME`, the newest). Running containers that use the volume are paused while it is copied, so a database sees at worst what it would see after a power cut. Restoring needs them stopped, and first saves the current data as `VOLUME@before-restore`.

Snapshots are compressed, and data that did not change is stored once, so repeating them is cheap. They are kept until `kaiten volume snapshots rm VOLUME@NAME`: `prune` and `volume rm` leave them alone. They are on the same disk as the volume, so they are not a backup.

### Blocking the network except for some sites

`kaiten run --allow-net github.com IMAGE` is for code you do not trust, such as an AI agent. The container reaches `github.com` on ports 80 and 443 and nothing else: no other site, no local network, nothing on your computer. Repeat the flag for more sites, and use `NAME:PORT` for other ports, such as `db.example.com:5432`.

It takes exact names (no `*.example.com`) and TCP only, and ports cannot be published. Names that lead to your computer or a private network are refused; `kaiten logs -t` shows why a connection failed. An allowed site can still receive anything the container sends it ([ADR 0007](docs/adr/0007-allow-net.md)).

### Undo

Removed containers and volumes are kept for 24 hours. `kaiten undo` brings back everything the last command removed, for example after `kaiten down -v`. `kaiten undo NAME` brings back one container or volume, and `kaiten undo --list` shows what is there. `kaiten undo --empty` deletes it all at once.

These are deleted right away and cannot be brought back: `--rm` containers, containers replaced by `up`, containers whose image is pruned with them, anything removed through the Docker API, build cache, and everything removed while less than 5% of the disk is free. A container also needs the exact image it was made from ([ADR 0005](docs/adr/0005-undo.md)).

### Starting containers at boot

```sh
kaiten run -d --name web --restart always -p 8080:80 nginx
kaiten system boot --enable
```

`--enable` is needed once per user. It installs and enables a systemd user unit, `kaiten-boot.service`, and turns on lingering, so your containers start when the machine boots, before you log in. Like Docker, it starts containers with `--restart always`, and those with `--restart unless-stopped` that you had not stopped yourself. `kaiten system boot --disable` turns it off, and `kaiten doctor` shows whether it is on. Without systemd, run `kaiten system boot` from cron with `@reboot`.

### Docker API

`kaiten system service` serves the Docker Engine API on a unix socket that only you can open (`$XDG_RUNTIME_DIR/kaiten/docker.sock` by default, or `--socket PATH`), so the `docker` CLI and Docker SDKs can drive kaiten:

```bash
kaiten system service &
export DOCKER_HOST=unix://$XDG_RUNTIME_DIR/kaiten/docker.sock
docker run --rm alpine echo hi
```

It serves only while it runs; there is still no daemon. Supported: ping, version and info; containers (create, list, inspect, start, stop, restart, kill, pause, unpause, rename, remove, wait, logs, attach for output); exec without stdin; images (list, inspect, pull, tag, remove). Stdin for `attach` and `exec`, builds, networks and volumes are not served, so `docker run -i`, `docker build` and `docker compose` do not work through it yet.

Registry mirrors and the registries searched for short names are set in `~/.config/kaiten/registries.json`:

```json
{
  "mirrors": {"docker.io": ["mirror.example.com"]},
  "search": ["docker.io", "quay.io"],
  "verify": {"ghcr.io/myorg": "/home/me/.config/kaiten/cosign.pub"}
}
```

`verify` makes pulls from a registry or repository prefix require a [cosign](https://github.com/sigstore/cosign) signature made with the given public key (ECDSA, Ed25519 or RSA, as `cosign generate-key-pair` writes). The signature must name the pulled manifest (or the index it came from) and the same repository; otherwise the pull fails and nothing is stored. Keyless signatures are not supported. Images already in the store, from `load` or `import`, are not checked again.

## kaiten.yml: build and run in one file

`kaiten.yml` replaces both the Dockerfile and docker-compose.yml:

```yaml
name: shop

images:
  api:
    from: python:3.12-alpine
    workdir: /app
    env: {PYTHONUNBUFFERED: "1"}
    steps:
      - copy: requirements.txt ./
      - run: pip install -r requirements.txt
        cache: /root/.cache/pip        # kept between builds, never in the image
      - copy: . ./
    cmd: python app.py

services:
  db:
    image: postgres:16-alpine
    env: {POSTGRES_PASSWORD: "${DB_PASSWORD:-secret}"}
    volumes: [pgdata:/var/lib/postgresql/data]
    ready: pg_isready -U postgres      # dependents wait until this succeeds
  api:
    image: api                         # built from images.api
    after: [db]
    ports: ["8000:8000"]
    env: {DATABASE_URL: "postgres://postgres:secret@db:5432/postgres"}
```

```bash
kaiten up          # build, start in order, stream logs; Ctrl-C stops
kaiten up -d       # in the background; unchanged services are left alone
kaiten down -v     # remove containers, the pod and named volumes
kaiten down --rmi local   # also remove the images the project built
kaiten build       # just build the images
```

On a first `up`, images for services that are not built locally are pulled while the build runs, and their progress appears after the build's.

How it differs from Docker, and why:

- **Pods instead of bridge networks.** A project's services share one network namespace and talk over `localhost`; every service name resolves to `127.0.0.1`. There is no bridge, NAT or DNS server. As in a Kubernetes pod, two services cannot listen on the same port. Projects that list `networks` get Docker-style separate networks instead, each service with its own namespace ([details](docs/kaiten-yml.md#separate-networks)).
- **Cheap layers.** Layers share chunks, so each step can be its own step; there is no reason to chain commands with `&&`.
- **Content-addressed copies.** `copy` steps chunk files straight into the store without starting a container. Copied files get a fixed mtime, so the layer depends only on file contents and unchanged copies are always cache hits. `copy --from=IMAGE` reuses another image's chunks without copying data.
- **Cache directories.** `cache:` on a `run` step mounts a persistent directory that is shared by all builds and never stored in the image.
- **Readiness, not just order.** `after:` orders services, and `ready:` runs a command inside a service until it succeeds before dependents start.

Variables `${VAR}` and `${VAR:-default}` come from the environment and a `.env` file next to `kaiten.yml`. Ignore files are `.kaitenignore` or `.dockerignore`.

See [docs/kaiten-yml.md](docs/kaiten-yml.md) for every field.

### Compose files

`kaiten up`, `down` and `build` also read `compose.yaml`, `compose.yml`, `docker-compose.yaml` or `docker-compose.yml` when there is no `kaiten.yml`, or any file named with `-f` whose name contains `compose`. Images, builds from a Dockerfile, environment, env files, ports, volumes, tmpfs, `depends_on` (with `service_healthy` waiting on the healthcheck and its timings), restart policies, resource limits, `extra_hosts`, `cap_add`, `privileged`, `shm_size`, `sysctls`, secrets read from files and profiles are supported. Keys kaiten does not support are ignored with a warning. Services share one network, so each needs its own port; see [Compose files](docs/kaiten-yml.md#compose-files).

### Dockerfiles

Existing Dockerfiles build with the same cached engine, including multi-stage builds:

```bash
kaiten build -t myapp:latest .
kaiten build -t myapp -f docker/Dockerfile --build-arg VERSION=2 .
```

A recipe can also point at one: `images: {app: {dockerfile: Dockerfile}}`. Supported: `FROM [--platform] [AS]`, `RUN` (with `--mount=type=cache|secret|ssh|bind|tmpfs`), `COPY`/`ADD` (`--from`, `--chown`; `ADD` also fetches URLs and unpacks local gzip, bzip2 and zstd archives), `ENV`, `ARG` (including `TARGETPLATFORM`, `TARGETARCH` and the other predefined platform arguments), `WORKDIR`, `USER`, `CMD`, `ENTRYPOINT`, `EXPOSE`, `LABEL`, `STOPSIGNAL`, `SHELL`, `VOLUME` (recorded in the image) and `HEALTHCHECK`. `ONBUILD` is ignored. `COPY` and `ADD` only read files inside the build context, also through symlinks.

```bash
kaiten build --target test .                          # stop at a stage
kaiten build --secret id=npm,src=$HOME/.npmrc .       # RUN --mount=type=secret,id=npm
kaiten build --secret id=token,env=GITHUB_TOKEN .
kaiten build --ssh default .                          # RUN --mount=type=ssh uses $SSH_AUTH_SOCK
```

Secrets and the SSH socket are mounted only while the step runs; they are never stored in a layer or in the build cache key.

## How it works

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
- The shim records state, writes logs and applies restart policies. With no daemon, `--restart` applies while the shim lives; after a reboot, `kaiten system boot` starts the containers again ([how to enable it](#starting-containers-at-boot)). When systemd shuts the machine down, the shim stops its container and does not restart it.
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

## Project Structure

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

## Not yet supported

`attach`, `network connect`/`disconnect`, anonymous volumes from `VOLUME`, `history`/`diff`, AppArmor and SELinux labels, logging drivers, swarm, and non-Linux hosts.

## License

BSD-3-Clause. See [LICENSE](LICENSE).
