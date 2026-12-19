# kaiten.yml reference

One file describes how to build a project's images and how to run its services. `kaiten build`, `kaiten up` and `kaiten down` read `kaiten.yml` (or `kaiten.yaml`) in the current directory, or the file passed with `-f`.

Unknown keys are errors, so typos fail early rather than being ignored.

## Top level

| Key | Meaning |
|---|---|
| `name` | Project name. It prefixes containers (`<name>-<service>`), volumes (`<name>_<volume>`) and image tags. The default is the directory name. |
| `images` | Build recipes, keyed by image name. |
| `services` | Containers to run, keyed by service name. |

`${VAR}` and `${VAR:-default}` are replaced anywhere in the file. Values come from the environment, then from `.env` next to the file.

## images.&lt;name&gt;

| Key | Meaning |
|---|---|
| `from` | Base image: a registry reference, another key of `images`, or `scratch`. |
| `dockerfile` | Build from a Dockerfile instead of `from`/`steps` (path relative to the file). |
| `context` | Directory that `copy` reads from. The default is the project directory. |
| `args` | Dockerfile `ARG` values. |
| `tag` | Tag for the result. The default is `<project>-<name>:latest`. |
| `env`, `workdir`, `user` | Apply to every step and to the final image. |
| `steps` | Ordered list; see below. |
| `cmd`, `entrypoint` | Default command. A list runs as given; a string is split like a shell would split it, but no shell runs. |
| `expose`, `labels`, `stop_signal` | Image metadata. |

### Steps

Each step has exactly one action.

```yaml
steps:
  - run: apk add --no-cache git        # runs with /bin/sh -c
  - run: npm ci
    cache: /root/.npm                  # one dir or a list
  - copy: package.json package-lock.json ./
  - copy: --chown=1000:1000 src/ /app/src/
  - copy: --from=builder /out/app /usr/local/bin/app
  - env: {NODE_ENV: production}
  - workdir: /app
  - user: node
```

- **run** executes in a throwaway container from the previous step's image, and its filesystem changes become a layer. It is cached on the parent image, the command, `cache` dirs, env, workdir and user. Use `kaiten build --no-cache` to force it. The build container uses the host network (or pasta) and an init, so Ctrl-C stops it.
- **cache** mounts persistent directories for that `run` only. They are shared by all builds and never stored in the image.
- **copy** is `[--from=IMAGE] [--chown=UID[:GID]] SRC... DST`. A relative `DST` is relative to the current workdir, and a trailing `/` or several sources means a directory. Sources are globs in `context`, filtered by `.kaitenignore` (or `.dockerignore`). Files are owned by root unless `--chown` is given, and they get a fixed mtime, so identical inputs always produce the identical layer. `--from` takes another recipe or any image and shares its chunks instead of copying data.
- **env**, **workdir** and **user** change the settings for the following steps and the final image.

## services.&lt;name&gt;

| Key | Meaning |
|---|---|
| `image` | A key of `images` (built automatically) or a registry reference (pulled if missing). |
| `command`, `entrypoint` | Override the image's. A list, or a string split like a shell would split it. |
| `env` | Map of variables. |
| `env_file` | One file or a list. |
| `ports` | `HOST:CONTAINER`, `IP:HOST:CONTAINER`, `[IPV6]:HOST:CONTAINER`, with `/udp` if needed. Ports are published on the project's pod, on the host's IPv4 addresses unless an IP is given; see [Ports and IPv6](#ports-and-ipv6). |
| `volumes` | `name:/path` for a project volume, `./dir:/path[:ro]` for a bind mount (relative to the file). |
| `tmpfs` | Paths to mount as tmpfs. |
| `after` | Services that must start (and be ready) first. |
| `ready` | Command run inside the service with `/bin/sh -c` until it exits 0, or a mapping with `cmd` and the timings below. After start-up it keeps running as the container's health check, so `kaiten ps` shows the service as healthy or unhealthy. Without `ready` the image's `HEALTHCHECK` is used. |
| `restart` | `no`, `always`, `unless-stopped`, `on-failure[:N]`. `always` and `unless-stopped` also apply after a reboot once `kaiten system boot --enable` has been run. |
| `user`, `workdir`, `read_only`, `init` | As for `kaiten run`. |
| `memory`, `cpus` | Limits, e.g. `512m` and `1.5`. |
| `cap_add`, `cap_drop`, `privileged`, `shm_size`, `group_add` | As for `kaiten run`. |
| `sysctls` | Map of kernel options, e.g. `net.core.somaxconn: 1024`. A `net.*` option applies to every service that shares the project's network. |
| `allow_net` | The only sites the service can reach, e.g. `[github.com, "db.example.com:5432"]`; see [Restricting a service](#restricting-a-service). |
| `container_name` | Name of the container, instead of `PROJECT-SERVICE`. Other services can also reach it by this name. |
| `hostname` | Host name inside the container, instead of the service name. |
| `labels` | Map of labels for the container. Labels that kaiten sets itself (`kaiten.*`) win. |
| `extra_hosts` | `HOST:IP` entries for `/etc/hosts`. `HOST:host-gateway` resolves to the host; services that share the project's network can then all reach services listening on the host's loopback address. |

### Readiness timings

```yaml
services:
  db:
    image: postgres:16-alpine
    ready:
      cmd: pg_isready -U postgres
      interval: 1s        # time between checks (default 250ms)
      timeout: 5s         # a check running longer is killed and counts as failed (default 30s)
      retries: 5          # give up after this many failures in a row (default: no limit)
      start_period: 30s   # failures in this time do not count toward retries
      start_interval: 1s  # time between checks during start_period (default: interval)
```

Durations are written like `500ms`, `10s` or `1m30s`. `kaiten up` keeps checking for at least 2 minutes after `start_period`, or longer when `retries` times `interval` is longer, and stops at the first success. When `retries` failures happen in a row, `up` stops with "service db is unhealthy". The first check runs as soon as the service starts, not after one `interval` as in Docker.

## Networking

All services of a project run in one pod: a shared network namespace connected to the host by pasta. Services reach each other on `localhost`, and each service name resolves to `127.0.0.1`. Each service therefore needs its own port, as in a Kubernetes pod. Published ports from every service are forwarded into the pod.

Without pasta, services use the host network directly and still reach each other via `localhost`.

### Separate networks

When any service lists `networks`, the project switches to separate networks, as in Docker:

```yaml
services:
  web:   {image: nginx, networks: [front], ports: ["8080:80"]}
  api:   {image: api, networks: [front, back]}
  db:    {image: postgres:16-alpine, networks: [back]}
```

Each service then gets its own network namespace and its own pasta for outbound traffic and its published ports, so two services can listen on the same port. Each network is a bridge inside the project's pod, and a service gets an address on every network it lists (`10.89.N.x`). Service names resolve to those addresses, but only for services that share a network with it; services on different networks cannot reach each other. Services without `networks` join a network called `default`. Requires `ip` from iproute2.

### Restricting a service

`allow_net` is `kaiten run --allow-net` for a service: it reaches the listed sites, the services it shares a network with, and nothing else.

```yaml
services:
  agent: {image: agent, allow_net: [api.anthropic.com, github.com]}
  db:    {image: postgres:16-alpine}
```

- Names are exact, TCP only, on ports 80 and 443 unless a port is given. The service cannot publish ports.
- The project switches to [separate networks](#separate-networks), so services reach each other by name and no longer on `localhost`. Put a service on another network to keep the restricted one away from it.
- A service it can reach may pass data on. Anything in `db` that opens connections on request, such as a proxy, is a way out.

## Compose files

`kaiten up`, `down` and `build` read a Compose file when the project has no `kaiten.yml`: `compose.yaml`, `compose.yml`, `docker-compose.yaml` or `docker-compose.yml`, in that order. `-f FILE` reads FILE as a Compose file when its name contains `compose`, and as a `kaiten.yml` otherwise.

| Compose | kaiten |
|---|---|
| `name`, `COMPOSE_PROJECT_NAME` | Project name; the directory name by default. |
| `image` | The image to pull, or the tag of the image built by `build`. |
| `build` (a path, or `context`, `dockerfile`, `args`, `target`) | Built with kaiten's Dockerfile builder. `target` picks the stage to build. |
| `command`, `entrypoint` | A string (split like a shell) or a list. |
| `environment`, `env_file` | A mapping or a list of `KEY=VALUE`; a key without a value takes it from the shell. |
| `ports` | Short syntax, or `target`, `published`, `host_ip`, `protocol`. |
| `volumes` | Short syntax, or `type` (`volume`, `bind`, `tmpfs`), `source`, `target`, `read_only`. A volume with only a container path gets a named volume of its own. |
| `depends_on` | A list or a mapping. `condition: service_healthy` waits for the dependency's `healthcheck` test, like `ready`. `service_completed_successfully` is treated as `service_started`. |
| `healthcheck` | `test`, `interval`, `timeout`, `retries`, `start_period` and `start_interval` become the service's `ready` check, which `service_healthy` waits for and which keeps running as the health check. |
| `restart`, `user`, `working_dir`, `read_only`, `init` | As for `kaiten.yml`. |
| `extra_hosts`, `cap_add`, `cap_drop`, `privileged`, `shm_size`, `group_add`, `sysctls` | As for `kaiten.yml`. `extra_hosts` and `sysctls` also take a mapping. |
| `secrets` | Secrets with a `file`, mounted read-only at `/run/secrets/NAME` or at `target`. `uid`, `gid` and `mode` are ignored; other kinds of secrets are ignored with a warning. |
| `mem_limit`, `cpus`, `deploy.resources.limits` | `memory` and `cpus`. |
| `container_name`, `hostname`, `labels` | As for `kaiten.yml`. `labels` also takes a list of `KEY=VALUE`. |
| `x-allow-net` | `allow_net` of `kaiten.yml`. Docker ignores keys that start with `x-`, so the file still works there, but without the restriction. |
| `profiles` | A service with profiles starts only when one of them is in `COMPOSE_PROFILES`. |

Variables use Compose syntax: `$VAR`, `${VAR}`, `${VAR:-default}`, `${VAR-default}`, `${VAR:+alt}`, `${VAR:?error}`, and `$$` for a literal `$`. They come from the shell and from a `.env` file next to the Compose file.

`networks` on a service works as described in [Separate networks](#separate-networks); aliases and network options are ignored. `expose` and `stop_grace_period` are accepted and ignored. Every other key, top-level sections such as `configs`, and options on named volumes are ignored with a warning. Override files such as `compose.override.yaml` are not merged.

Services run in one pod as described under [Networking](#networking): they reach each other by service name, but two services cannot listen on the same port.

## Ports and IPv6

A port published without an IP, such as `8080:80`, listens on the host's IPv4 addresses. Most applications in containers listen on IPv4 only, or on both IPv4 and IPv6, so this reaches them all. A client that tries `localhost` as `::1` first, as curl and browsers do, is refused there and retries on `127.0.0.1`.

pasta cannot forward IPv6 connections to an IPv4 listener. If the port also listened on the host's IPv6 addresses, an IPv6 connection to an application that listens on IPv4 only would be reset instead of refused, and `localhost` would fail. For an application that listens on IPv6, publish the port on IPv6 as well: `-p 8080:80 -p [::]:8080:80`, or `[::]:8080:80` in `ports`.

## Lifecycle

- `kaiten up` pulls missing images (three at a time), builds the project's images, then starts services in `after` order: services whose dependencies are all up start together, and each waits for its `ready` check. A service whose configuration is unchanged and that is still running is left alone; otherwise it is recreated. If a service fails, `up` lists which services are up, which failed and which were not started. Without `-d` it streams all logs prefixed with the service name, and Ctrl-C stops the services.
- Containers of services that are no longer in the file are reported as orphans; `up --remove-orphans` removes them.
- `kaiten down` stops services in reverse `after` order, so a service stops before what it depends on, then removes the containers (orphans included) and the pod. It removes everything it can and reports every failure. With `-v` it also removes the project's volumes; `--rmi local` removes the images the project built, and `--rmi all` also the images its services pulled.
