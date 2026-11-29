# Kaiten Benchmarks

Reproducible benchmarks comparing kaiten with Docker on the same machine.
Results are written to `bench/results/` (markdown and hyperfine JSON).

## Requirements

- a built `kaiten` (built automatically if missing)
- `hyperfine`, `python3`, `curl`
- Docker with `docker compose` and BuildKit, for the comparisons (each suite
  still runs kaiten alone without Docker)

```bash
sudo apt install hyperfine
```

## Running

```bash
bench/run_all.sh                       # every suite, writes results/summary.md
bench/run_all.sh lifecycle io          # selected suites
DOCKER_COLD_PULL=1 bench/run_all.sh pull   # also `docker rmi` the pull images first
```

kaiten uses `$KAITEN_ROOT` (default `~/.cache/kaiten-bench`), never your real
store. `RUNS` sets hyperfine runs (default 10). Temporary stores, build
contexts and datasets go to `$BENCH_TMP` (default `~/.cache/kaiten-bench-tmp`)
rather than `/tmp`, because `/tmp` is often tmpfs while Docker's store is on
disk; keep both on the same filesystem for a fair comparison.

| suite | measures |
|---|---|
| `footprint` | install size, idle memory, per-container and N-container memory |
| `pull` | cold pull time, disk usage of common images, rmi + GC |
| `lifecycle` | run, create, start, rm, exec, ps, inspect, logs, stop, pause latency |
| `io` | image reads (cold and warm), metadata walks, writes, copy-up inside containers |
| `build` | kaiten.yml vs Dockerfile builds: cold, cached, source and dependency changes |
| `dedup` | disk cost of small changes to large files; startup vs image size |
| `transfer` | commit, save, load, push, pull from a local registry |
| `compose` | `kaiten up/down` vs `docker compose up/down`, memory of a running stack |
| `vfs` | the original KaitenFS import, dedup and lazy-startup benchmarks |
| `micro` | Go microbenchmarks of the chunker, chunk store, layers and VFS |

`benchmark_import.sh`, `benchmark_dedup.sh` and `benchmark_startup.sh` run on a
dataset from `generate_dataset.sh` (`FILES` x `SIZE_MB`, default 5000 x 1 MB).

Profiling a container's shim: `KAITEN_SHIM_PROFILE=/tmp/shim.prof kaiten run ...`
writes a CPU profile (and a heap profile 15 s in) for `go tool pprof`.
