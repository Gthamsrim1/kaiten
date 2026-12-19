<div align="center">

<a href="#quick-start"><img src="docs/logo/Kaiten-animated.svg" alt="Kaiten" width="620"></a>

### Run Docker images with no daemon and no root

Chunks shared between images are stored once, compressed. Six common alpine images take 289 MB instead of Docker's 511 MB.

[![Release](https://img.shields.io/github/v/release/Gthamsrim1/kaiten?style=flat-square&color=FF5F0F&labelColor=2B0F0A)](https://github.com/Gthamsrim1/kaiten/releases)
[![License](https://img.shields.io/badge/license-BSD--3--Clause-FF5F0F?style=flat-square&labelColor=2B0F0A)](LICENSE)
[![Go Reference](https://img.shields.io/badge/go-reference-FF5F0F?style=flat-square&labelColor=2B0F0A&logo=go&logoColor=white)](https://pkg.go.dev/github.com/Gthamsrim1/kaiten)
[![Stars](https://img.shields.io/github/stars/Gthamsrim1/kaiten?style=flat-square&color=FFB347&labelColor=2B0F0A)](https://github.com/Gthamsrim1/kaiten/stargazers)

**[Quick start](#quick-start)** · **[Install](#install)** · **[Benchmarks](#how-it-compares)** · **[What it can do](#what-do-you-want-to-do)** · **[kaiten.yml](#one-file-for-build-and-run)** · **[How it works](#how-it-works)** · **[Docs](#documentation)**

</div>

![Kaiten demo](docs/demo.gif)

Kaiten is a container engine for the development loop and for small machines. It follows the Docker CLI, so most commands and flags work unchanged.

| **0 MB** | **96 ms** | **87–137 ms** | **+0.3 MB** |
|:---:|:---:|:---:|:---:|
| memory when nothing runs | `run --rm alpine true` | rebuild after a source change | change a line in a 200 MB file |
| Docker: ~137 MB | Docker: 306 ms | Docker: 500–634 ms | Docker: +200 MB |

> **Status:** beta (v0.9.1), Linux only.

## Quick start

```bash
curl -fsSL https://raw.githubusercontent.com/Gthamsrim1/kaiten/main/install.sh | bash
kaiten doctor      # checks your system and prints the command that fixes each problem
```

```bash
kaiten run -d --name web -p 8080:80 nginx:alpine
kaiten exec -it web sh
kaiten logs -f web
```

## Install

The line above works on any distribution, and `kaiten self-update` updates it. A package manager also installs the dependencies and keeps kaiten updated. Pick yours:

<details>
<summary><b>Debian, Ubuntu, Kali, Mint</b></summary>

```bash
curl -fsSL https://gthamsrim1.github.io/kaiten/kaiten.asc | sudo gpg --dearmor -o /etc/apt/keyrings/kaiten.gpg
echo "deb [signed-by=/etc/apt/keyrings/kaiten.gpg] https://gthamsrim1.github.io/kaiten/apt stable main" | sudo tee /etc/apt/sources.list.d/kaiten.list
sudo apt update && sudo apt install kaiten
```

Or from the Ubuntu PPA:

```bash
sudo add-apt-repository ppa:gthamsrim1/kaiten && sudo apt install kaiten
```

</details>

<details>
<summary><b>Fedora, RHEL, Rocky, Alma</b></summary>

```bash
sudo curl -fsSL -o /etc/yum.repos.d/kaiten.repo https://gthamsrim1.github.io/kaiten/kaiten.repo && sudo dnf install kaiten
```

Or from Fedora COPR:

```bash
sudo dnf copr enable gthamsrim1/kaiten && sudo dnf install kaiten
```

</details>

<details>
<summary><b>Arch, Alpine, Nix, Homebrew</b></summary>

| | |
|---|---|
| Arch, Manjaro | `yay -S kaiten-bin` |
| Alpine | `sudo apk add --allow-untrusted kaiten_*.apk` from the [release page](https://github.com/Gthamsrim1/kaiten/releases) |
| Nix | `nix run github:Gthamsrim1/kaiten -- version` or `nix profile install github:Gthamsrim1/kaiten` |
| Homebrew on Linux | `brew install gthamsrim1/tap/kaiten` |

Alpine needs the package from the release page until kaiten is accepted into aports.

</details>

<details>
<summary><b>mise, Go, Docker, GitHub Actions, dev containers</b></summary>

| | |
|---|---|
| mise, eget, ubi | `mise use -g ubi:Gthamsrim1/kaiten`, `eget Gthamsrim1/kaiten` |
| Go | `CGO_ENABLED=0 go install github.com/Gthamsrim1/kaiten/cmd/kaiten@latest` |
| From Docker | `docker run --rm -u $(id -u):$(id -g) -v ~/.local/bin:/out ghcr.io/gthamsrim1/kaiten` |
| GitHub Actions | `- uses: Gthamsrim1/kaiten@v0.9.1` |
| Dev containers | `"features": {"ghcr.io/gthamsrim1/kaiten/kaiten:1": {}}` |

</details>

<details>
<summary><b>From source</b></summary>

```bash
sudo apt install uidmap passt
CGO_ENABLED=0 go build -ldflags="-s -w" -o kaiten ./cmd/kaiten   # static binary
```

</details>

<details>
<summary><b>What it needs</b></summary>

Linux 5.11+ with user namespaces, FUSE and overlayfs, plus `uidmap`, `passt`, util-linux and a systemd user session for resource limits. [Requirements](docs/usage.md#requirements) says what each one is for and what happens without it.

Releases are signed with the key in [packaging/kaiten-release.asc](packaging/kaiten-release.asc). [packaging/README.md](packaging/README.md) covers how they are built and how to package kaiten for a distribution.

</details>

## How it compares

| | Kaiten | Docker | Podman |
|---|---|---|---|
| 6 common alpine images on disk | **289 MB** | 511 MB | 627 MB |
| Start an image that isn't stored (`node -e 0`, local registry) | **0.86 s** lazy, 2.7 s gzip | 4.9 s | 4.1 s |
| `run --rm alpine true` | **96 ms** | 306 ms | 434 ms |
| `exec` / `ps` | **22 / 6 ms** | 169 / 85 ms | 248 / 108 ms |
| Rebuild after a source change | **87–137 ms** | 500–634 ms | 2341–2538 ms |
| Change one line of a 200 MB file | **+0.3 MB** | +200 MB | +200 MB |
| Install size | **12 MB** | 265 MB of binaries | 113 MB of binaries |
| Idle memory | **0** | ~137 MB | 0.2 MB |
| Memory per idle container (10 running) | ~5.5 MB | ~18 MB, plus the daemons | **0.3 MB** |
| First full read of a 124 MB file in a fresh container | 347 ms | **174 ms** | 253 ms |
| Append 1 byte to a 124 MB image file | 315 ms | **269 ms** | |

**Where the others win:** Docker is faster in the last two rows. Kaiten decompresses image chunks the first time a container reads them, which slows that first read. Podman uses less memory per running container. [BENCHMARKS.md](BENCHMARKS.md) has the method.

<details>
<summary><b>What the numbers include</b></summary>

- **Docker's install** is dockerd, containerd, runc, the CLI and the rest; Podman's is podman, conmon, runc, netavark and the rest.
- **Docker's idle memory** is dockerd and containerd; Podman's is catatonit.
- **Lazy start** is for images pushed as zstd:chunked: kaiten fetches the files a container reads and completes the image in the background. nerdctl with the nydus snapshotter took 1.0 s for the same `node -e 0`.

</details>

## What do you want to do?

<details>
<summary><img src="docs/icons/shield.svg" width="20" height="20" align="absmiddle" alt="">&nbsp; <b>Run code I don't trust</b>, such as an AI agent</summary>

```bash
kaiten run --allow-net github.com IMAGE
```

The container reaches `github.com` on ports 80 and 443 and nothing else: no other site, no local network, nothing on your computer. An allowed site can still receive anything the container sends it. [More](docs/usage.md#blocking-the-network-except-for-some-sites)

</details>

<details>
<summary><img src="docs/icons/undo.svg" width="20" height="20" align="absmiddle" alt="">&nbsp; <b>Get back something I removed</b></summary>

```bash
kaiten undo          # everything the last command removed, even after `down -v`
kaiten undo --list   # what can still be brought back
```

Removed containers and volumes are kept for 24 hours, with [some exceptions](docs/usage.md#undo), such as `--rm` containers.

</details>

<details>
<summary><img src="docs/icons/pulse.svg" width="20" height="20" align="absmiddle" alt="">&nbsp; <b>Find out why a container stopped</b></summary>

```bash
kaiten why web       # the reason in plain words, and what to try next
kaiten debug web     # a shell with tools, even in a distroless container
kaiten events --since 1h
```

[More](docs/usage.md#finding-out-what-went-wrong)

</details>

<details>
<summary><img src="docs/icons/snapshot.svg" width="20" height="20" align="absmiddle" alt="">&nbsp; <b>Save a volume before a risky change</b></summary>

```bash
kaiten volume snapshot pgdata before-migration
kaiten volume restore pgdata@before-migration
```

Data that did not change is stored once, so repeating snapshots is cheap. They are on the same disk as the volume, so they are not a backup. [More](docs/usage.md#volume-snapshots)

</details>

<details>
<summary><img src="docs/icons/disk.svg" width="20" height="20" align="absmiddle" alt="">&nbsp; <b>See and free disk space</b></summary>

```bash
kaiten system df -v
kaiten system prune --dry-run   # show what would go, remove nothing
```

[More](docs/usage.md#disk-usage-and-pruning)

</details>

<details>
<summary><img src="docs/icons/network.svg" width="20" height="20" align="absmiddle" alt="">&nbsp; <b>Connect containers to each other</b></summary>

```bash
kaiten network create backend
kaiten run -d --name db --network backend -e POSTGRES_PASSWORD=secret postgres:16-alpine
kaiten run -it --network backend postgres:16-alpine psql -h db -U postgres
```

Containers on a network reach each other by name. [More](docs/usage.md#networks)

</details>

<details>
<summary><img src="docs/icons/power.svg" width="20" height="20" align="absmiddle" alt="">&nbsp; <b>Start containers when the machine boots</b></summary>

```bash
kaiten run -d --name web --restart always -p 8080:80 nginx
kaiten system boot --enable   # once per user
```

[More](docs/usage.md#starting-containers-at-boot)

</details>

<details>
<summary><img src="docs/icons/terminal.svg" width="20" height="20" align="absmiddle" alt="">&nbsp; <b>Keep using the <code>docker</code> command or an SDK</b></summary>

```bash
kaiten system service &
export DOCKER_HOST=unix://$XDG_RUNTIME_DIR/kaiten/docker.sock
docker run --rm alpine echo hi
```

`docker run -i`, `docker build` and `docker compose` do not work through it yet. [What is supported](docs/usage.md#docker-api)

</details>

<details>
<summary><img src="docs/icons/layers.svg" width="20" height="20" align="absmiddle" alt="">&nbsp; <b>Build a Dockerfile</b>, also for another platform</summary>

```bash
kaiten build -t myapp .
kaiten build --platform linux/arm64 -t myapp .
kaiten build --secret id=npm,src=$HOME/.npmrc .
```

Multi-stage builds, cache mounts, secrets and SSH work. [What is supported](docs/usage.md#dockerfiles)

</details>

<details>
<summary><img src="docs/icons/seal.svg" width="20" height="20" align="absmiddle" alt="">&nbsp; <b>Use a mirror, or only accept signed images</b></summary>

Both are set in `~/.config/kaiten/registries.json`. Images from a prefix under `verify` must carry a [cosign](https://github.com/sigstore/cosign) signature made with your key. [Example](docs/usage.md#mirrors-search-and-signatures)

</details>

<details>
<summary><img src="docs/icons/list.svg" width="20" height="20" align="absmiddle" alt="">&nbsp; <b>See every command</b></summary>

| Area | Commands |
|---|---|
| Containers | `run create start stop restart kill rm ps logs exec inspect wait pause unpause top stats cp rename port commit export attach update diff why debug` |
| Images | `pull push images rmi tag import save load login logout images df image prune builder prune history` |
| Projects | `build up down` |
| System | `volume create/ls/rm/inspect/prune/snapshot/snapshots/restore`, `network create/ls/rm/inspect/prune/connect/disconnect`, `system df/prune/info/check/service/boot`, `undo`, `events`, `doctor`, `self-update`, `version` |

[Flags and details](docs/usage.md#commands)

</details>

## One file for build and run

`kaiten.yml` replaces both the Dockerfile and docker-compose.yml. Existing [Compose files](docs/usage.md#compose-files) and [Dockerfiles](docs/usage.md#dockerfiles) work too.

```yaml
name: shop

images:
  api:
    from: python:3.12-alpine
    workdir: /app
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
```

```bash
kaiten up                 # build, start in order, stream logs; Ctrl-C stops
kaiten up -d              # in the background; unchanged services are left alone
kaiten down -v            # remove containers, the pod and named volumes
kaiten down --rmi local   # also remove the images the project built
kaiten build              # just build the images
```

A project's services share one network and talk over `localhost`, so two services cannot listen on the same port unless you [give them separate networks](docs/kaiten-yml.md#separate-networks). [Every field](docs/kaiten-yml.md) · [How it differs from Docker](docs/usage.md#how-it-differs-from-docker)

## How it works

```mermaid
flowchart LR
    A["node image"] --> S
    B["python image"] --> S
    C["your build"] --> S
    S[("Chunk store<br/>each chunk kept once,<br/>compressed")] --> F["FUSE<br/>read-only image"]
    F --> O["overlayfs<br/>adds a writable layer"]
    O --> P["Your container<br/>rootless, seccomp,<br/>own namespaces"]
    classDef image fill:#FFB347,stroke:#2B0F0A,color:#2B0F0A
    classDef store fill:#FF5F0F,stroke:#2B0F0A,color:#2B0F0A
    classDef run fill:#2B0F0A,stroke:#FF5F0F,color:#FFB347
    class A,B,C image
    class S store
    class F,O,P run
```

- **Chunk-level deduplication.** Files are split into content-defined chunks and stored by SHA-256, so content shared between *any* images, layers or rebuilds is stored once. Docker only shares byte-identical layers.
- **No extraction.** Images are served straight from the chunk store, and writes go to overlayfs at native speed.
- **No daemon.** Each running container has one small supervisor process (~16 MB, similar to containerd-shim); nothing runs when no container does.
- **Rootless, with Docker's defaults.** Root in a container is your own user outside it, with Docker's default capabilities and seccomp profile. A container cannot reach services on your `127.0.0.1` unless you allow it.
- **Checked and crash-safe.** Downloads must match their digests, a power loss leaves either the old file or the complete new one, and `kaiten system check` verifies the whole store.

**Not supported yet:** anonymous volumes from `VOLUME`, AppArmor and SELinux labels, logging drivers, swarm, multi-platform image indexes, and non-Linux hosts.

## Documentation

| | |
|---|---|
| [Using Kaiten](docs/usage.md) | Every command area, flags, networks, registries, the Docker API |
| [kaiten.yml](docs/kaiten-yml.md) | Every field, and Compose files |
| [How Kaiten works](docs/internals.md) | Runtime, security, crash safety, source layout, tests |
| [Design decisions](docs/adr) | Why lazy pull, undo, networks and the rest work the way they do |
| [Benchmarks](BENCHMARKS.md) | Method and full results |

<details>
<summary><b>Work on Kaiten</b></summary>

```bash
go test ./...           # unit, namespace and end-to-end tests
go test -race ./...
```

No real root or network is needed. [Testing](docs/internals.md#testing) explains how the tests run, and [Project structure](docs/internals.md#project-structure) shows where things are.

</details>

## License

BSD-3-Clause. See [LICENSE](LICENSE).
