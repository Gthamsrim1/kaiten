# Using Kaiten

Everything the `kaiten` command does, beyond the quick start in the [README](../README.md).

- [Requirements](#requirements)
- [Commands](#commands)
- [Running containers](#running-containers): [keys and attach](#keys-and-attach), [ports](#ports), [networks](#networks), [health and output formats](#health-and-output-formats)
- [Images and registries](#images-and-registries): [limits and platforms](#saving-pulling-and-pushing), [lazy start](#lazy-start), [mirrors and signatures](#mirrors-search-and-signatures)
- [Disk usage and pruning](#disk-usage-and-pruning)
- [Finding out what went wrong](#finding-out-what-went-wrong)
- [Volume snapshots](#volume-snapshots)
- [Blocking the network except for some sites](#blocking-the-network-except-for-some-sites)
- [Undo](#undo) and [events](#events)
- [Starting containers at boot](#starting-containers-at-boot)
- [Docker API](#docker-api)
- [kaiten.yml and Docker files](#kaitenyml-and-docker-files): [how it differs](#how-it-differs-from-docker), [Compose files](#compose-files), [Dockerfiles](#dockerfiles)

## Requirements

- Linux 5.11+ with user namespaces, FUSE and overlayfs (most distributions)
- `uidmap` (newuidmap/newgidmap) and an entry in `/etc/subuid` and `/etc/subgid`. Without it only root can be mapped, and images that switch users (nginx, postgres, redis) fail.
- `passt` (pasta) for networking and `-p` port publishing. Without it containers use the host network.
- `nsenter` and `unshare` (util-linux), and a systemd user session for `--memory`, `--cpus`, `--pids-limit`, `pause` and `stats`.

No root is needed to run anything. Data lives in `~/.local/share/kaiten` (or `$KAITEN_ROOT`).

## Commands

Kaiten follows the Docker CLI, so most commands and flags work unchanged.

| Area | Commands |
|---|---|
| Containers | `run create start stop restart kill rm ps logs exec inspect wait pause unpause top stats cp rename port commit export attach update diff why debug` |
| Images | `pull push images rmi tag import save load login logout images df image prune builder prune history` |
| Projects | `build up down` (from `kaiten.yml` or a Compose file, see below) |
| System | `volume create/ls/rm/inspect/prune/snapshot/snapshots/restore`, `network create/ls/rm/inspect/prune/connect/disconnect`, `system df/prune/info/check/service/boot`, `undo`, `events`, `doctor`, `self-update`, `version` |

## Running containers

`run` supports `-d -i -t --rm --name -e --env-file -v --mount --tmpfs --shm-size -p -P -w -u -h --entrypoint --network (pasta, host, none, container:NAME, NETWORK) --allow-net --dns --add-host --read-only --restart -m --cpus --pids-limit --init --privileged --cap-add --cap-drop --security-opt --device --gpus all --ulimit --sysctl --group-add -l --stop-signal --stop-timeout --pull --log-opt`, and Docker's health check flags `--health-cmd --health-interval --health-timeout --health-start-period --health-retries --no-healthcheck`. `--add-host NAME:host-gateway` resolves to the host.

### Keys and attach

In a terminal, an attached `run` (no `-d`) and a foreground `up` take two keys: `w` opens a tab showing the images still downloading in the background (`w`, `q` or Esc returns; output in the meantime is held and shown afterwards), and `d` detaches, leaving the container or services running. With `-i` the keys are Ctrl-P `w` and Ctrl-P `d`, so every other key reaches the container. Set `KAITEN_NO_KEYS=1` to turn this off ([ADR 0002](adr/0002-attach-keys.md)).

`kaiten attach CONTAINER` connects to a running container's output, and to its input if it was started with `-i`. With `-it`, Ctrl-P Ctrl-Q detaches. Without a terminal in the container Ctrl-C detaches: it does not stop the container, as it would in Docker. `kaiten update` changes the restart policy, `-m`, `--cpus` and `--pids-limit` of a container without recreating it, and `0` removes a limit.

### Ports

`-p HOST:CONTAINER` publishes on the host's IPv4 addresses; add `-p [::]:HOST:CONTAINER` for IPv6 (see [Ports and IPv6](kaiten-yml.md#ports-and-ipv6)). `-P` publishes every port the image `EXPOSE`s. With neither, each exposed port is forwarded from `127.0.0.1` on the same port when that port is free, so the container is reachable from this machine but not from the network, much like Docker's bridge address; a port that is already taken is skipped with a note.

### Networks

`kaiten network create NAME` makes a network that containers join with `run --network NAME`. Containers on the same network reach each other by container name, can listen on the same ports, and cannot reach containers on other networks. Each still has its own outbound connection and published ports. Requires `ip` from iproute2 and pasta.

```bash
kaiten network connect NAME CONTAINER      # join another network, also while running
kaiten network disconnect NAME CONTAINER
```

Each container gets an address in `10.90.N.0/24`. Names come from `/etc/hosts`, which kaiten keeps up to date, and from a DNS server at `10.90.N.1` that answers from the same list and passes everything else on to the host's servers (or `--dns`). A container started on no network of this kind runs in a user namespace of its own and has to be stopped before it can join one ([ADR 0009](adr/0009-shared-network-pod.md)).

### Health and output formats

`ps`, `images`, `volume ls`, `inspect` and `stats` accept Docker's `--format` templates (`table`, `json`, `{{.Names}}`) and `ps`, `images` and `volume ls` accept `--filter` (`name`, `label`, `status`, `health`, `ancestor`, `dangling`, `reference`). Containers with a health check, from the image's `HEALTHCHECK` or `--health-cmd`, are probed for as long as they run and show `(healthy)` or `(unhealthy)` in `ps`.

## Images and registries

### Saving, pulling and pushing

`kaiten save` writes archives that both `docker load` and OCI tools accept (docker-archive plus an OCI image layout), and `kaiten load` reads `docker save` output or an OCI layout. `kaiten login` stores credentials in Docker's credential helper (`credsStore`, `credHelpers`) when one is configured, and pulls reuse existing `docker login` credentials. Pulls resume interrupted downloads. For `zstd:chunked` layers (as `podman push --compression-format zstd:chunked` writes them) kaiten reads the layer's table of contents and, when at least a quarter of the layer is already stored, downloads only the files it does not have; each file is checked against its digest and the reassembled layer against the image's diff ID, and any mismatch falls back to downloading the whole layer. One image (or one `load` or `import`) may unpack to at most 64 GB and 1,000,000 files, and unpacking stops when less than 256 MB of disk is left; `KAITEN_MAX_IMAGE_GB` and `KAITEN_MAX_IMAGE_FILES` change the limits ([ADR 0008](adr/0008-image-limits.md)). An image without a linux/amd64 build runs its 386 build (arm64 hosts likewise fall back to arm). Pushes upload layers in parallel, mount layers that already exist in another repository of the registry, and send large layers in chunks. `kaiten push --compression zstd:chunked` writes zstd:chunked layers instead of gzip, so the image starts lazily with kaiten and pulls partially with podman; it needs Docker 23 or newer to pull ([ADR 0003](adr/0003-push-zstd-chunked.md)).

### Lazy start

`run`, `create` and `up` start zstd:chunked images without pulling them first. They fetch each layer's table of contents and start the container right away. Files are fetched in ranges as the container reads them, and each chunk is checked against its digest. A detached `kaiten __fill` downloads the rest in the background, checks the layer against the image's diff ID and stores it like a normal pull. `kaiten pull` and the commands that read layer content (`save`, `push`, `build`) finish such an image first, and `rmi` stops its background pull. A service of `up` can't reach a registry on the host's `localhost` from its pod, so an image from one finishes pulling before the service starts; `--network container:NAME` always waits for the whole image. Gzip layers are always pulled before the container starts. See [ADR 0001](adr/0001-lazy-pull.md).

### Mirrors, search and signatures

Registry mirrors and the registries searched for short names are set in `~/.config/kaiten/registries.json`:

```json
{
  "mirrors": {"docker.io": ["mirror.example.com"]},
  "search": ["docker.io", "quay.io"],
  "verify": {"ghcr.io/myorg": "/home/me/.config/kaiten/cosign.pub"}
}
```

`verify` makes pulls from a registry or repository prefix require a [cosign](https://github.com/sigstore/cosign) signature made with the given public key (ECDSA, Ed25519 or RSA, as `cosign generate-key-pair` writes). The signature must name the pulled manifest (or the index it came from) and the same repository; otherwise the pull fails and nothing is stored. Keyless signatures are not supported. Images already in the store, from `load` or `import`, are not checked again.

## Disk usage and pruning

`kaiten system df` shows what images, containers, logs, volumes, build cache and unfinished downloads take on disk, and how much of it no container uses. `-v` lists every image, container and volume. `kaiten images df` lists the images only. Images share chunks, so "only here" is the part no other image uses.

`system prune`, `container prune`, `image prune`, `volume prune`, `network prune` and `builder prune` list what they remove and how much it frees, then ask. `-f` removes without asking, which scripts need, and `--dry-run` only shows the list.

## Finding out what went wrong

`kaiten why NAME` says in plain words why a container stopped, or why it is unhealthy: the exit code or signal, whether it ran out of memory, whether you stopped it, hints from its log, and what to try next.

`kaiten debug NAME` opens a shell with tools inside a running container that has none, such as a distroless image. The shell sees the container's processes and network, and its files are in `/target`. The tools come from `alpine`, or from another image with `--image`, and install with `apk add` without touching the container. Changes under `/target` do change the container's files.

## Volume snapshots

`kaiten volume snapshot VOLUME [NAME]` saves the data in a volume, for example before a database migration, and `kaiten volume restore VOLUME@NAME` puts it back (without `@NAME`, the newest). Running containers that use the volume are paused while it is copied, so a database sees at worst what it would see after a power cut. Restoring needs them stopped, and first saves the current data as `VOLUME@before-restore`.

Snapshots are compressed, and data that did not change is stored once, so repeating them is cheap. They are kept until `kaiten volume snapshots rm VOLUME@NAME`: `prune` and `volume rm` leave them alone. They are on the same disk as the volume, so they are not a backup.

## Blocking the network except for some sites

`kaiten run --allow-net github.com IMAGE` is for code you do not trust, such as an AI agent. The container reaches `github.com` on ports 80 and 443 and nothing else: no other site, no local network, nothing on your computer. Repeat the flag for more sites, and use `NAME:PORT` for other ports, such as `db.example.com:5432`.

It takes exact names (no `*.example.com`) and TCP only, and ports cannot be published. Names that lead to your computer or a private network are refused; `kaiten logs -t` shows why a connection failed. In a project, use [`allow_net`](kaiten-yml.md#restricting-a-service) in `kaiten.yml` or `x-allow-net` in a Compose file. An allowed site can still receive anything the container sends it ([ADR 0007](adr/0007-allow-net.md)).

## Undo

Removed containers and volumes are kept for 24 hours. `kaiten undo` brings back everything the last command removed, for example after `kaiten down -v`. `kaiten undo NAME` brings back one container or volume, and `kaiten undo --list` shows what is there. `kaiten undo --empty` deletes it all at once.

These are deleted right away and cannot be brought back: `--rm` containers, containers replaced by `up`, containers whose image is pruned with them, anything removed through the Docker API, build cache, and everything removed while less than 5% of the disk is free. A container also needs the exact image it was made from ([ADR 0005](adr/0005-undo.md)).

## Events

`kaiten events` prints what happens to containers, images, volumes and networks as it happens: starts, exits with their code, health changes, pulls, removals. `--since 1h` also shows the past hour, `--until 0s` stops at now, `--filter` selects by `type`, `event`, `container`, `image`, `volume`, `network` or `label`, and `--format json` prints one JSON object per line. The log keeps about the last 8 MB.

## Starting containers at boot

```sh
kaiten run -d --name web --restart always -p 8080:80 nginx
kaiten system boot --enable
```

`--enable` is needed once per user. It installs and enables a systemd user unit, `kaiten-boot.service`, and turns on lingering, so your containers start when the machine boots, before you log in. Like Docker, it starts containers with `--restart always`, and those with `--restart unless-stopped` that you had not stopped yourself. `kaiten system boot --disable` turns it off, and `kaiten doctor` shows whether it is on. Without systemd, run `kaiten system boot` from cron with `@reboot`.

## Docker API

`kaiten system service` serves the Docker Engine API on a unix socket that only you can open (`$XDG_RUNTIME_DIR/kaiten/docker.sock` by default, or `--socket PATH`), so the `docker` CLI and Docker SDKs can drive kaiten:

```bash
kaiten system service &
export DOCKER_HOST=unix://$XDG_RUNTIME_DIR/kaiten/docker.sock
docker run --rm alpine echo hi
```

It serves only while it runs; there is still no daemon. Supported: ping, version and info; containers (create, list, inspect, start, stop, restart, kill, pause, unpause, rename, remove, wait, logs, attach for output); exec without stdin; images (list, inspect, pull, tag, remove). Stdin for `attach` and `exec`, builds, networks and volumes are not served, so `docker run -i`, `docker build` and `docker compose` do not work through it yet.

## kaiten.yml and Docker files

[kaiten-yml.md](kaiten-yml.md) describes every field of `kaiten.yml`.

On a first `up`, images for services that are not built locally are pulled while the build runs, and their progress appears after the build's.

### How it differs from Docker

- **Pods instead of bridge networks.** A project's services share one network namespace and talk over `localhost`; every service name resolves to `127.0.0.1`. There is no bridge, NAT or DNS server. As in a Kubernetes pod, two services cannot listen on the same port. Projects that list `networks` get Docker-style separate networks instead, each service with its own namespace ([details](kaiten-yml.md#separate-networks)).
- **Cheap layers.** Layers share chunks, so each step can be its own step; there is no reason to chain commands with `&&`.
- **Content-addressed copies.** `copy` steps chunk files straight into the store without starting a container. Copied files get a fixed mtime, so the layer depends only on file contents and unchanged copies are always cache hits. `copy --from=IMAGE` reuses another image's chunks without copying data.
- **Cache directories.** `cache:` on a `run` step mounts a persistent directory that is shared by all builds and never stored in the image.
- **Readiness, not just order.** `after:` orders services, and `ready:` runs a command inside a service until it succeeds before dependents start.

Variables `${VAR}` and `${VAR:-default}` come from the environment and a `.env` file next to `kaiten.yml`. Ignore files are `.kaitenignore` or `.dockerignore`.

### Compose files

`kaiten up`, `down` and `build` also read `compose.yaml`, `compose.yml`, `docker-compose.yaml` or `docker-compose.yml` when there is no `kaiten.yml`, or any file named with `-f` whose name contains `compose`. Images, builds from a Dockerfile, environment, env files, ports, volumes, tmpfs, `depends_on` (with `service_healthy` waiting on the healthcheck and its timings), restart policies, resource limits, `extra_hosts`, `cap_add`, `privileged`, `shm_size`, `sysctls`, `container_name`, `hostname`, `labels`, secrets read from files and profiles are supported. Keys kaiten does not support are ignored with a warning. Services share one network, so each needs its own port; see [Compose files](kaiten-yml.md#compose-files).

### Dockerfiles

Existing Dockerfiles build with the same cached engine, including multi-stage builds:

```bash
kaiten build -t myapp:latest .
kaiten build -t myapp -f docker/Dockerfile --build-arg VERSION=2 .
```

A recipe can also point at one: `images: {app: {dockerfile: Dockerfile}}`. Supported: `FROM [--platform] [AS]`, `RUN` (with `--mount=type=cache|secret|ssh|bind|tmpfs`), `COPY`/`ADD` (`--from`, `--chown`; `ADD` also fetches URLs and unpacks local gzip, bzip2 and zstd archives), `ENV`, `ARG` (including `TARGETPLATFORM`, `TARGETARCH` and the other predefined platform arguments), `WORKDIR`, `USER`, `CMD`, `ENTRYPOINT`, `EXPOSE`, `LABEL`, `STOPSIGNAL`, `SHELL`, `VOLUME` (recorded in the image) and `HEALTHCHECK`. `ONBUILD` is ignored. `COPY` and `ADD` only read files inside the build context, also through symlinks.

`kaiten build --platform linux/arm64 .` builds for another kind of machine, one platform at a time. Stages that start with `FROM --platform=$BUILDPLATFORM` still run natively, so a cross-compiling Dockerfile needs nothing else. A `RUN` in a stage for the other platform needs QEMU (package `qemu-user-binfmt`, or `qemu-user-static` on older systems); kaiten says so if it is missing.

```bash
kaiten build --target test .                          # stop at a stage
kaiten build --secret id=npm,src=$HOME/.npmrc .       # RUN --mount=type=secret,id=npm
kaiten build --secret id=token,env=GITHUB_TOKEN .
kaiten build --ssh default .                          # RUN --mount=type=ssh uses $SSH_AUTH_SOCK
```

Secrets and the SSH socket are mounted only while the step runs; they are never stored in a layer or in the build cache key.
