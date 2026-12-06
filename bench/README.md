# Kaiten Benchmarks

Reproducible benchmarks comparing kaiten with Docker, rootless Docker and
Podman on the same machine, plus nerdctl with the nydus snapshotter for cold
starts.
Results are written to `bench/results/` (markdown and hyperfine JSON).

## Requirements

- a built `kaiten` (built automatically if missing)
- `hyperfine`, `python3`, `curl`
- any of the engines to compare with; each suite runs kaiten alone when none
  is reachable:
  - `docker`: Docker with `docker compose` and BuildKit
  - `docker-rootless`: the `rootless` docker context that
    `dockerd-rootless-setuptool.sh install` creates (needs `rootlesskit`)
  - `podman`: Podman, plus `podman-compose` for the compose suite
  - `nydus` (coldstart suite only): nerdctl with the nydus snapshotter, set up
    as below

```bash
sudo apt install hyperfine
```

## Running

```bash
bench/run_all.sh                       # every suite, writes results/summary.md
bench/run_all.sh lifecycle io          # selected suites
ENGINES="podman" bench/run_all.sh      # compare with a subset of engines
```

kaiten uses `$KAITEN_ROOT` (default `~/.cache/kaiten-bench`), never your real
store. `RUNS` sets hyperfine runs (default 10). `XFER_RUNS` sets how many times the
transfer suite repeats each step before taking the median (default 5). `SETTLE` sets how long the
footprint suite waits before reading memory (default 12 s, as the compose
suite does). Temporary stores, build
contexts and datasets go to `$BENCH_TMP` (default `~/.cache/kaiten-bench-tmp`)
rather than `/tmp`, because `/tmp` is often tmpfs while Docker's store is on
disk; keep both on the same filesystem for a fair comparison.

| suite | measures |
|---|---|
| `footprint` | install size, idle memory, per-container and N-container memory |
| `pull` | cold pull time, disk usage of common images, rmi + GC |
| `coldstart` | `run` of an image that is not stored: eager gzip, kaiten's lazy zstd:chunked, nydus |
| `lifecycle` | run, create, start, rm, exec, ps, inspect, logs, stop, pause latency |
| `io` | image reads (cold and warm), metadata walks, writes, copy-up inside containers |
| `build` | kaiten.yml vs Dockerfile builds: cold, cached, source and dependency changes |
| `dedup` | disk cost of small changes to large files; startup vs image size |
| `transfer` | commit, save, load, push, pull from a local registry |
| `compose` | `kaiten up/down` vs `docker compose up/down`, memory of a running stack |
| `vfs` | the original KaitenFS import, dedup and lazy-startup benchmarks |
| `micro` | Go microbenchmarks of the chunker, chunk store, layers and VFS |

## nydus

nydus is a lazy-loading snapshotter, so it is compared only where lazy loading
matters: the coldstart suite, which leaves it out with a warning when it is not
set up. `bench/nydus` runs nerdctl as root in its own `nydusbench` namespace
with the nydus snapshotter and maps `alpine`, `python:3-alpine` and
`node:22-alpine` to their RAFS conversions. It expects the
nydus binaries (`nerdctl`, `nydusify`, `nydus-image`, `nydusd`,
`containerd-nydus-grpc`) in `bin/` and their configs in `etc/` under
`$NYDUS_BENCH` (default `~/.local/opt/nydus-bench`).

`bench/nydus-setup.sh` starts a registry on `localhost:5001` (`NB_PORT`) in its
own kaiten store, `~/.cache/kaiten-nbreg`, and fills it with each bench image as
gzip, zstd:chunked (`podman push --compression-format zstd:chunked`) and nydus
(`nydusify convert`). The coldstart suite runs it for you. The root part, once
per boot for the snapshotter:

```bash
NB=~/.local/opt/nydus-bench
sudo cp /etc/containerd/config.toml /etc/containerd/config.toml.bak-nydus
sudo tee -a /etc/containerd/config.toml < $NB/etc/containerd-nydus.toml >/dev/null
sudo systemctl reset-failed nydus-snapshotter 2>/dev/null
sudo systemd-run --unit nydus-snapshotter $NB/bin/containerd-nydus-grpc --config $NB/etc/snapshotter.toml
sudo systemctl restart containerd
printf '#!/bin/sh\nfor i in $(seq 50); do pgrep -x nydusd >/dev/null || break; sleep 0.1; done\nrm -rf /var/lib/containerd/io.containerd.snapshotter.v1.nydus/cache/*\n' |
  sudo tee /usr/local/sbin/kaiten-bench-nydus-reset >/dev/null
sudo chmod 755 /usr/local/sbin/kaiten-bench-nydus-reset
echo "$USER ALL=(root) NOPASSWD: $NB/bin/nerdctl, /usr/local/sbin/kaiten-bench-nydus-reset" |
  sudo tee /etc/sudoers.d/kaiten-bench-nydus >/dev/null
sudo chmod 440 /etc/sudoers.d/kaiten-bench-nydus
```

coldstart then calls `sudo -n`. The reset helper empties nydus's blob cache, so
every run fetches from the registry. `nydusd-config.fusedev.json` prefetches
the whole image in the
background and does not validate chunk digests; kaiten checks each chunk it reads.

To undo: `sudo systemctl stop nydus-snapshotter`, restore
`/etc/containerd/config.toml.bak-nydus`, `sudo systemctl restart containerd`,
remove `/etc/sudoers.d/kaiten-bench-nydus` and
`/usr/local/sbin/kaiten-bench-nydus-reset`, and
`KAITEN_ROOT=~/.cache/kaiten-nbreg kaiten rm -f nbreg`.

`benchmark_import.sh`, `benchmark_dedup.sh` and `benchmark_startup.sh` run on a
dataset from `generate_dataset.sh` (`FILES` x `SIZE_MB`, default 5000 x 1 MB).

Profiling a container's shim: `KAITEN_SHIM_PROFILE=/tmp/shim.prof kaiten run ...`
writes a CPU profile (and a heap profile 15 s in) for `go tool pprof`.
