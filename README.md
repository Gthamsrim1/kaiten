# Kaiten

[![Made with Go][made-with-go]](https://go.dev)
[![GoDoc Reference](https://pkg.go.dev/badge/github.com/Gthamsrim1/kaiten)](https://pkg.go.dev/github.com/Gthamsrim1/kaiten)
[![License][license-badge]][license-url]
[![GitHub stars](https://img.shields.io/github/stars/Gthamsrim1/kaiten)](https://github.com/Gthamsrim1/kaiten/stargazers)


[license-badge]: https://img.shields.io/badge/license-BSD--3--Clause-blue?style=flat-square
[license-url]: https://github.com/Gthamsrim1/kaiten/blob/main/LICENSE
[made-with-go]: https://img.shields.io/badge/Made%20with-Go-00ADD8?style=flat-square&logo=go&logoColor=white

Kaiten is a daemonless, rootless container engine that runs Docker images. It is a single 9 MB binary with no background service, and it stores images in a deduplicated, compressed chunk store, so the same images take much less disk than in Docker.

> **Project Status:** Experimental (v0.3.1)

```bash
kaiten run -d --name web -p 8080:80 nginx:alpine
kaiten exec -it web sh
kaiten logs -f web
```

## Why it is small

| | Kaiten | Docker |
|---|---|---|
| Install | one 9 MB binary | 265 MB of binaries (dockerd, containerd, runc, CLI, ...) |
| Idle memory | 0 (no daemon) | ~118 MB (dockerd + containerd) |
| 6 common alpine images on disk | 281 MB | 743 MB |
| `run --rm alpine true` | 73 ms | 261 ms |
| `exec` / `ps` | 8 / 5 ms | 174 / 80 ms |
| Rebuild after a source change | 59 ms | 508 ms |
| Change one line of a 200 MB file | +0.2 MB | +200 MB |

Docker is faster at the first read of a large file in a fresh container (for example, `node` starts in 684 ms vs 328 ms), because kaiten decompresses image chunks through FUSE.

See [BENCHMARKS.md](BENCHMARKS.md) for the method.

- **Chunk-level deduplication.** Files are split into content-defined chunks and stored by SHA-256, so content shared between *any* images, layers or rebuilds is stored once. Docker only shares byte-identical layers.
- **Compression at rest.** Chunks are stored zstd-compressed when that saves space.
- **No extraction.** A container's image is served read-only over FUSE straight from the chunk store; kernel overlayfs adds a writable layer on top, so writes run at native speed.
- **No daemon.** Each running container has one small supervisor process (~16 MB, similar to containerd-shim); nothing runs when no container does.

## Requirements

- Linux 5.11+ with user namespaces, FUSE and overlayfs (most distributions)
- `uidmap` (newuidmap/newgidmap) and an entry in `/etc/subuid` and `/etc/subgid`. Without it only root can be mapped, and images that switch users (nginx, postgres, redis) fail.
- `passt` (pasta) for networking and `-p` port publishing. Without it containers use the host network.
- `nsenter` and `unshare` (util-linux), and a systemd user session for `--memory`, `--cpus`, `--pids-limit`, `pause` and `stats`.

```bash
sudo apt install uidmap passt
go build -ldflags="-s -w" -o kaiten ./cmd/kaiten
```

No root is needed to run anything. Data lives in `~/.local/share/kaiten` (or `$KAITEN_ROOT`).

## Commands

Kaiten follows the Docker CLI, so most commands and flags work unchanged.

| Area | Commands |
|---|---|
| Containers | `run create start stop restart kill rm ps logs exec inspect wait pause unpause top stats cp rename port commit` |
| Images | `pull push images rmi tag import save load login logout image prune` |
| Projects | `build up down` (from `kaiten.yml`, see below) |
| System | `volume create/ls/rm/inspect/prune`, `system df/prune/info`, `version` |

`run` supports `-d -i -t --rm --name -e --env-file -v --tmpfs -p -P -w -u -h --entrypoint --network (pasta, host, none) --dns --add-host --read-only --restart -m --cpus --pids-limit --init --privileged --cap-add --cap-drop -l --stop-signal --stop-timeout --pull`.

`kaiten save` writes docker-archive tarballs that `docker load` accepts, and `kaiten load` reads `docker save` output. `kaiten login` and pulls also reuse existing `docker login` credentials.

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
kaiten build       # just build the images
```

How it differs from Docker, and why:

- **Pods instead of bridge networks.** A project's services share one network namespace and talk over `localhost`; every service name resolves to `127.0.0.1`. There is no bridge, NAT or DNS server. As in a Kubernetes pod, two services cannot listen on the same port.
- **Cheap layers.** Layers share chunks, so each step can be its own step; there is no reason to chain commands with `&&`.
- **Content-addressed copies.** `copy` steps chunk files straight into the store without starting a container. Copied files get a fixed mtime, so the layer depends only on file contents and unchanged copies are always cache hits. `copy --from=IMAGE` reuses another image's chunks without copying data.
- **Cache directories.** `cache:` on a `run` step mounts a persistent directory that is shared by all builds and never stored in the image.
- **Readiness, not just order.** `after:` orders services, and `ready:` runs a command inside a service until it succeeds before dependents start.

Variables `${VAR}` and `${VAR:-default}` come from the environment and a `.env` file next to `kaiten.yml`. Ignore files are `.kaitenignore` or `.dockerignore`.

See [docs/kaiten-yml.md](docs/kaiten-yml.md) for every field.

### Dockerfiles

Existing Dockerfiles build with the same cached engine, including multi-stage builds:

```bash
kaiten build -t myapp:latest .
kaiten build -t myapp -f docker/Dockerfile --build-arg VERSION=2 .
```

A recipe can also point at one: `images: {app: {dockerfile: Dockerfile}}`. Supported: `FROM [AS]`, `RUN`, `COPY`/`ADD` (local files, `--from`, `--chown`), `ENV`, `ARG`, `WORKDIR`, `USER`, `CMD`, `ENTRYPOINT`, `EXPOSE`, `LABEL`, `STOPSIGNAL`. `HEALTHCHECK`, `VOLUME`, `SHELL` and `ONBUILD` are ignored, and `ADD` does not fetch URLs or unpack archives.

## How it works

```
kaiten run (your user)
 └─ shim: new user + mount namespace, root inside, your uid outside
     ├─ FUSE: image tree served read-only from the chunk store
     ├─ overlayfs: FUSE lower + per-container upper dir (writes)
     ├─ /dev, volumes, /etc/hosts|hostname|resolv.conf
     └─ pid 1: new pid/uts/ipc/net/cgroup namespaces, /proc, /sys,
        masked paths, pivot_root, capability drop, user switch, exec
```

- The shim records state, writes logs and applies restart policies. With no daemon, `--restart` applies while the shim lives; it does not restart containers after a reboot.
- `exec` joins the container's namespaces with nsenter.
- pasta provides rootless networking and port publishing.
- Limits come from a delegated systemd user scope per container.

## Project Structure

```
cmd/kaiten       CLI
cmd/kaitenfs     mount a versioned KaitenFS repository
internal/
    cas/         compressed content-addressed chunk store
    chunk/       content-defined chunking
    layer/       OCI layer <-> entries, layer merging, whiteouts
    image/       image metadata, tags, GC, docker-archive, OCI config
    registry/    OCI distribution client (pull, push, auth)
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
```

- **Namespace tests**: tests that need to be root for mounts (FUSE, overlayfs, devpts, capabilities, `pivot_root`) re-run themselves inside `unshare -Urm` through `internal/nstest`, so no real root is needed.
- **End-to-end tests**: `tests/e2e` builds the binary and drives the CLI against a temporary store. The test image is imported from the repository's `rootfs/`, or from the host's busybox, so no network is needed.
- **Skips**: tests skip when user namespaces are unavailable; multi-user tests also skip without `uidmap`.
- **Registry tests** use an in-process fake registry.

## Not yet supported

`attach`, healthchecks, user-defined networks (`network create`), anonymous volumes from `VOLUME`, `export`/`history`/`diff`, `cp` into stopped containers, seccomp and AppArmor profiles, logging drivers, swarm, and non-Linux hosts.

## License

BSD-3-Clause. See [LICENSE](LICENSE).
