# Benchmarks

All benchmarks were collected on a development build of Kaiten.

## Test Environment

| Component | Value |
|----------|-------|
| Language | Go 1.26 |
| Operating System | Kali Linux |
| Filesystem | ext4 |
| Benchmark Tool | hyperfine, GNU time |

---

# Prototype measurements (v0.1)

The import, deduplication and lazy-loading figures in this section come from the
v0.1 prototype and have not been re-run. The current numbers are in
[Kaiten vs Docker](#kaiten-vs-docker-v032) below.

# Import Performance

## Alpine Linux Root Filesystem

| Metric | Value |
|--------|------:|
| Files | 84 |
| Directories | 97 |
| Symbolic Links | 335 |
| Total Filesystem Objects | **516** |
| Dataset Size | **8.7 MB** |
| Content Objects Stored | **177** |
| Import Time | **270 ms** |

---

# Deduplication

Re-importing the same Alpine root filesystem produced:

| Metric | Value |
|--------|------:|
| Additional Content Objects | **0** |

This demonstrates complete content deduplication through content-addressed storage.

---

# Lazy Loading

Synthetic benchmark using a 5 GB filesystem containing **5,000 × 1 MB** random files.

| Metric | Lazy Loading | Eager Loading |
|--------|-------------:|--------------:|
| Data Loaded During Restore | On Demand | 5.0 GB |
| Files Loaded During Restore | On Demand | 5,000 |
| Runtime Startup | **390 ms** | **4.62 s** |

The benchmark measures runtime initialization before executing the target application. Lazy loading avoids reading file contents until they are first accessed, significantly reducing startup latency for large snapshots.

---

# Benchmark Methodology

## Import

```bash
time ./kaiten import <rootfs>
```

## Startup

```bash
time sudo ./kaiten run /bin/true
```

## Deduplication

```bash
./kaiten import <rootfs>
./kaiten import <rootfs>

find kaiten-data/objects -type f | wc -l
```
---
# Kaiten vs Docker (v0.3.2)

Same machine for both engines: Kali Linux, kernel 7.1, 16 CPUs, Go 1.26, Docker 28.5 with containerd and BuildKit, pasta networking and `newuidmap` installed. Every number comes from `bench/run_all.sh`; raw results are in `bench/results/`.

**Both stores are on the same ext4 disk.** kaiten's store, temporary stores, build contexts and datasets live under `~/.cache`, and Docker's under `/var/lib/docker`.

> **Correction.** Figures published for v0.2.0–v0.3.1 were measured with kaiten's store and temporary files in `/tmp`, which is tmpfs (RAM) on the test machine, while Docker's store was on ext4. That favoured kaiten in disk-heavy tests. Memory figures could also include unrelated kaiten containers running on the machine. All numbers below except the image pull times were re-measured with both engines on ext4 and only the benchmark's own processes counted.

Docker's `exec` baseline is about 160 ms and kaiten's about 8 ms; the in-container I/O times include it.

## Summary

| | kaiten | Docker |
|---|---:|---:|
| Install size | **9.1 MB** | 264.7 MB |
| Idle memory (no containers) | **0** | 249.9 MB |
| `run --rm alpine true` | **86 ms** | 265 ms |
| `exec` / `ps` / `inspect` | **10 / 6 / 10 ms** | 150 / 67 / 92 ms |
| Rebuild after a source change | **59–85 ms** | 481–545 ms |
| One-line change to a 200 MB file | **0.1 MB** stored | 200 MB |
| 6 common alpine images on disk | **283 MB** | 657 MB |
| `up -d` of 5 services / `down` | **281 / 130 ms** | 1419 / 1715 ms |
| `run node -e 0` (124 MB binary, cold) | 733 ms | **333 ms** |
| `commit` of 50 MB | 436 ms | **298 ms** |

Docker wins on the first read of a large file in a fresh container. Its layers are plain files already in the page cache, while kaiten decompresses chunks through FUSE on the first read; reads after that come from the page cache for both.

## Footprint

| | kaiten | Docker |
|---|---:|---:|
| Binaries | 9.1 MB (one file) | 264.7 MB (docker, dockerd, containerd, shim, runc, proxy, init, ctr, buildx) |
| Daemons, idle | none | 249.9 MB RSS |
| One idle container: runtime process | 28.2 MB RSS / 26.6 MB PSS (shim + FUSE image server) | 20.8 MB (containerd-shim), daemons grew 0.6 MB |
| 10 containers: start all | **823 ms** | 2223 ms |
| 10 containers: runtime memory | **152.3 MB** PSS | 203.3 MB, plus 256.3 MB of daemons |
| 10 containers: `rm -f` all | 533 ms | **184 ms** |

## Images: pull and disk

alpine, nginx:alpine, python:3-alpine, redis:alpine, postgres:16-alpine and node:22-alpine, cold for both engines, pulled alternately image by image.

| | kaiten | Docker |
|---|---:|---:|
| On disk, apparent / allocated | **249 / 283 MB** | 657 MB (`docker system df`) |
| `rmi` all + garbage collection | 395 ms, 0 bytes left | |
| Pull all six (network-bound; two runs, v0.2.0) | **55 s / 134 s** | 88 s / 158 s |

All six images uncompress to 689 MB. kaiten stores them in 36% of that, through chunk-level deduplication across images plus zstd; layer and image metadata are 0.8 MB.

The pull times are from the v0.2.0 measurement, when kaiten's store was in `/tmp` (tmpfs). Pulls are bound by the network rather than the disk, so that matters little here. A re-run for v0.3.2 happened on a slow, unstable connection and measured mostly the network (406 s vs 564 s, with a 119 s stall on kaiten's alpine pull and a 376 s stall on Docker's node:22-alpine pull), so it is not used.

## Container lifecycle (ms, mean ± stddev of 10)

| | kaiten | Docker |
|---|---:|---:|
| `run --rm alpine true` | **86 ± 18** | 265 ± 21 |
| `run --rm --init alpine echo hi` | **78 ± 11** | 264 ± 16 |
| `run --rm python:3-alpine python -c pass` | **212 ± 15** | 326 ± 33 |
| `run --rm node:22-alpine node -e 0` | 733 ± 78 | **333 ± 43** |
| `create` / `start -a` / `rm` (median) | **7.5 / 84 / 8** | 91 / 248 / 77 |
| `exec true` | **9.5** | 150 |
| `ps -a`, `inspect`, `logs` | **6–10** | 67–92 |
| `images` | **32** | 95 |
| `stop` (with --init), `pause`+`unpause` | **60, 13** | 124, 176 |

## Filesystem inside a container (ms, mean of 5, including exec)

| | kaiten | Docker |
|---|---:|---:|
| Read 124 MB binary, first in a fresh container | 331 | **160** |
| Read it again | **16** | 150 |
| `node -e 0`, first in a fresh container | 560 | **181** |
| Python stdlib imports, first / again | 1853 / **224** | **1565** / 388 |
| `find /`, first / again | **110 / 94** | 222 / 171 |
| `ls -lR /usr` | **58** | 188 |
| Write 256 MB + fsync | **238** | 400 |
| Create + delete 2000 files | **160** | 275 |
| Copy-up: append 1 byte to a 124 MB file | 354 | **256** |

## Builds (ms, one run each)

The same Python app, 200 source files plus an 8 MB asset, built three ways.

| | kaiten.yml | kaiten (Dockerfile) | docker build |
|---|---:|---:|---:|
| Cold | 7170 | 6520 | 6779 |
| Rebuild, nothing changed | **64** | **61** | 374 |
| Rebuild, app.py changed | **70** | **59** | 545 |
| Rebuild, one of 200 sources changed | **85** | **61** | 481 |
| Rebuild, dependency added (pip reruns) | 7002 | 6460 | **6142** |

Steps that run `pip` are bound by the network and Python, so all three are within noise there. After all builds, kaiten's whole store was 110 MB; Docker reported 247 MB of images plus 8.4 MB of build cache.

## Deduplication: changing a 200 MB file

| | kaiten | Docker |
|---|---:|---:|
| Create the file | 205.5 MB | 200.0 MB |
| Append one line | **0.1 MB** | 200.0 MB |
| Overwrite 16 bytes in the middle | **0.3 MB** | 200.0 MB |
| `run --rm true` on alpine / on the 200 MB image | **75 / 86 ms** | 253 / 265 ms |

Docker copies the whole changed file into a new layer; kaiten stores only the chunks that differ. Startup does not depend on image size for either engine.

## Transfer (python:3-alpine)

| | kaiten | Docker |
|---|---:|---:|
| `commit` (50 MB of changes) | 436 | **298** |
| `save` (53.5 MB archive, both) | **497** | 1430 |
| `load`, image already present | **121** | 289 |
| `push` to a local registry | **1764** | 3829 |
| `push` again | **21** | 84 |
| `pull` back what was pushed | 28 | |

Archives are interchangeable: `docker load` accepts kaiten's, and `kaiten load` reads `docker save` output, including Docker 25+'s OCI-layout form.

## Multi-service projects: 5 Python services chained with after / depends_on

| | kaiten up/down | docker compose |
|---|---:|---:|
| `up -d` | **281 ms** | 1419 ms |
| `up -d`, nothing changed | **17 ms** | 161 ms |
| `down` | **130 ms** | 1715 ms |
| Memory, settled (RSS) | 158 MB runtime + 157 MB containers | 86 MB runtime + 110 MB containers + 353 MB daemons |

kaiten's runtime memory includes the pod's pasta process, which provides the stack's network. With `--init`, kaiten's pid 1 is a small Go process where Docker uses tini, which accounts for most of the container-memory difference.

## Storage engine (Go microbenchmarks, approximate)

| | throughput |
|---|---:|
| Content-defined chunking (streaming) | 214 MB/s |
| Layer ingestion (tar → chunks, parallel compress + write) | 183 MB/s |
| Chunk store put: compressible / random / duplicate | 745 / 268 / 777 MB/s |
| Chunk read: cached / from disk (decompress) | 13.5 GB/s / 666 MB/s |
| Merge 5 layers × 5000 entries | 8.4 ms |

## Import and lazy startup (300 × 1 MB random files)

| | |
|---|---:|
| `kaiten import` of the 300 MB directory as an image | 1.40 s |
| Chunks added by importing it a second time | 0 |
| `run --rm true` on alpine / on the 300 MB image | 79 / 86 ms |

## What the benchmarks changed

Running this suite during v0.2.0 development turned up several performance problems, which were fixed. These before/after pairs compare kaiten with itself under the same conditions; they were taken with the store in `/tmp`, so the absolute values differ from the tables above.

| | before | after |
|---|---:|---:|
| Cold FUSE read of a 124 MB file in a container | 1.75 s | 0.30 s |
| `run node -e 0` | 1181 ms | 625–684 ms |
| `run python -c pass` | 292 ms | 192–230 ms |
| Chunker | 63 MB/s | 213 MB/s |
| Layer ingestion | 47 MB/s, 2.1 GB allocated per 20 MB | 186 MB/s, 21 MB |
| `load` of an image already present | 1245 ms | 17 ms |
| `push` again | 1392 ms | 35 ms |
| Pull back a pushed image | 1853 ms | 20 ms |
| `commit` of 50 MB | 970 ms | 290 ms |

How:

- **Faster chunk decoding:** sized zstd output buffers keep zstd on its fast path, and decode buffers are pooled with reference counts.
- **Parallel prefetch:** sequential readers get chunks decoded ahead of them in parallel, and FUSE requests are 1 MiB instead of 128 KiB.
- **Less GC thrashing in the shim:** the soft memory limit now sits above a startup burst, and the decode cache is emptied when idle.
- **Faster chunker:** the hash loop runs on local variables without modulo, and each file no longer gets its own 4 MiB buffer.
- **No double hashing:** chunks are no longer SHA-256 hashed twice.
- **Remembered layer identities:** diffIDs and pushed-blob digests are recorded, so known layers are never rebuilt or downloaded again.

## Reproducing

```bash
bench/run_all.sh                          # everything; results in bench/results/
DOCKER_COLD_PULL=1 bench/run_all.sh pull  # cold docker pulls (removes those six images first)
bench/run_all.sh io build                 # selected suites
```

Temporary files go to `$BENCH_TMP` (default `~/.cache/kaiten-bench-tmp`). Keep it on the same filesystem as Docker's store.
