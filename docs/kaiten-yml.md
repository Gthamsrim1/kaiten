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
| `ports` | `HOST:CONTAINER`, `IP:HOST:CONTAINER`, with `/udp` if needed. Ports are published on the project's pod. |
| `volumes` | `name:/path` for a project volume, `./dir:/path[:ro]` for a bind mount (relative to the file). |
| `tmpfs` | Paths to mount as tmpfs. |
| `after` | Services that must start (and be ready) first. |
| `ready` | Command run inside the service with `/bin/sh -c` until it exits 0, for up to 2 minutes. |
| `restart` | `no`, `always`, `unless-stopped`, `on-failure[:N]`. |
| `user`, `workdir`, `read_only`, `init` | As for `kaiten run`. |
| `memory`, `cpus` | Limits, e.g. `512m` and `1.5`. |

## Networking

All services of a project run in one pod: a shared network namespace connected to the host by pasta. Services reach each other on `localhost`, and each service name resolves to `127.0.0.1`. Each service therefore needs its own port, as in a Kubernetes pod. Published ports from every service are forwarded into the pod.

Without pasta, services use the host network directly and still reach each other via `localhost`.

## Lifecycle

- `kaiten up` builds missing images, then starts services in `after` order, waiting for each `ready` check. A service whose configuration is unchanged and that is still running is left alone; otherwise it is recreated. Without `-d` it streams all logs prefixed with the service name, and Ctrl-C stops the services.
- `kaiten down` stops and removes the project's containers and pod. With `-v` it also removes the project's volumes.
