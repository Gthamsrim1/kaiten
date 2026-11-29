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
# Kaiten vs Docker (v0.2.0)

Same machine: Kali Linux, kernel 7.1, 16 CPUs, ext4, Docker 28 with containerd and BuildKit. Every number below comes from `bench/run_all.sh`; raw results are in `bench/results/`. Docker's `exec` baseline is about 170 ms and kaiten's is about 8 ms, and the in-container I/O times below include it.

kaiten ran without `uidmap` and `passt` installed: root-only id mapping and host or `none` networking. pasta networking and port publishing are not benchmarked.

## Summary

| | kaiten | Docker |
|---|---:|---:|
| Install size | **8.9 MB** | 264.7 MB |
| Idle memory (no containers) | **0** | 117.7 MB |
| 6 common alpine images on disk | **281 MB** | 743 MB |
| `run --rm alpine true` | **73 ms** | 261 ms |
| `exec` / `ps` / `inspect` | **8 / 5 / 9 ms** | 174 / 80 / 84 ms |
| Rebuild after a source change | **59 ms** | 508 ms |
| One-line change to a 200 MB file | **0.2 MB** stored | 200.3 MB |
| `up -d` of 5 services / `down` | **444 / 274 ms** | 1435 / 1583 ms |
| `run node -e 0` (124 MB binary, cold) | 684 ms | **328 ms** |

Where Docker wins is the first read of a large file in a fresh container. Docker's layers are plain files already in the page cache, while kaiten decompresses chunks through FUSE on the first read; reads after that come from the page cache on both.

## Footprint

| | kaiten | Docker |
|---|---:|---:|
| Binaries | 8.9 MB (one file) | 264.7 MB (docker, dockerd, containerd, shim, runc, proxy, init, ctr, buildx) |
| Daemons, idle | none | 117.7 MB RSS |
| One idle container: runtime process | 17.3 MB RSS / 15.7 MB PSS (shim + FUSE image server) | 19.0 MB (containerd-shim) |
| 10 containers: start all | **894 ms** | 3030 ms |
| 10 containers: runtime memory | **93.6 MB** PSS | 184.3 MB, plus 126.5 MB of daemons |
| 10 containers: `rm -f` all | 526 ms | **200 ms** |

## Images: pull and disk

alpine, nginx:alpine, python:3-alpine, redis:alpine, postgres:16-alpine and node:22-alpine, cold for both engines.

| | kaiten | Docker |
|---|---:|---:|
| Pull all six (network-bound; two runs) | **55 s / 134 s** | 88 s / 158 s |
| On disk, apparent / allocated | **249 / 281 MB** | 657 / 743 MB (`docker system df`) |
| `rmi` all + garbage collection | 211 ms, 0 bytes left | |

All six images uncompress to 689 MB. kaiten stores them in 36% of that, through chunk-level deduplication across images plus zstd. Layer and image metadata are 0.8 MB.

## Container lifecycle (ms, mean ± stddev of 10)

| | kaiten | Docker |
|---|---:|---:|
| `run --rm alpine true` | **73 ± 8** | 261 ± 10 |
| `run --rm --init alpine echo hi` | **83 ± 23** | 290 ± 34 |
| `run --rm python:3-alpine python -c pass` | **230 ± 51** | 365 ± 78 |
| `run --rm node:22-alpine node -e 0` | 684 ± 161 | **328 ± 41** |
| `create` / `start -a` / `rm` (median) | **8 / 68 / 8** | 88 / 249 / 78 |
| `exec true` | **8.4** | 174 |
| `ps -a`, `inspect`, `logs`, `images` | **5–9** | 80–91 |
| `stop` (with --init), `pause`+`unpause` | **59, 14** | 137, 182 |

## Filesystem inside a container (ms, mean of 5, including exec)

| | kaiten | Docker |
|---|---:|---:|
| Read 124 MB binary, first in a fresh container | 367 | **172** |
| Read it again | **17** | 156 |
| `node -e 0`, first in a fresh container | 585 | **254** |
| Python stdlib imports, first / again | 1765 / **265** | **1572** / 374 |
| `find /`, first / again | **149 / 56** | 221 / 174 |
| `ls -lR /usr` | **92** | 184 |
| Write 256 MB + fsync | **166** | 382 |
| Create + delete 2000 files | **61** | 289 |
| Copy-up: append 1 byte to a 124 MB file | **311** | 388 |

## Builds (ms, one run each)

The same Python app, 200 source files plus an 8 MB asset, built three ways.

| | kaiten.yml | kaiten (Dockerfile) | docker build |
|---|---:|---:|---:|
| Cold | 5855 | 7074 | 6567 |
| Rebuild, nothing changed | **54** | **55** | 394 |
| Rebuild, app.py changed | **59** | **57** | 421 |
| Rebuild, one of 200 sources changed | **59** | **61** | 508 |
| Rebuild, dependency added (pip reruns) | **5656** | 6043 | 5726 |

Steps that run `pip` are bound by the network and Python, so all three are within noise there. kaiten pays about 0.4 s per `run` step for cold FUSE reads of the toolchain. After all builds, kaiten's whole store was 119 MB; Docker reported 776 MB of images plus 654 MB of build cache.

## Deduplication: changing a 200 MB file

| | kaiten | Docker |
|---|---:|---:|
| Create the file | 205.2 MB | 199.7 MB |
| Append one line | **0.2 MB** | 200.3 MB |
| Overwrite 16 bytes in the middle | **0.3 MB** | 200.3 MB |
| `run --rm true` on alpine / on the 200 MB image | **67 / 80 ms** | 298 / 256 ms |

Docker copies the whole changed file into a new layer. kaiten stores only the chunks that differ, and startup does not depend on image size for either engine.

## Transfer (python:3-alpine)

| | kaiten | Docker |
|---|---:|---:|
| `commit` (50 MB of changes) | 290 | 289 |
| `save` (53.5 MB archive, both) | **459** | 519 |
| `load`, image already present | **17** | 133 |
| `push` to a local registry | **1802** | 3175 |
| `push` again | **35** | 81 |
| `pull` back what was pushed | 20 | |

Archives are interchangeable: `docker load` accepts kaiten's, and `kaiten load` reads `docker save` output, including Docker 25+'s OCI-layout form.

## Multi-service projects: 5 Python services chained with after / depends_on

| | kaiten up/down | docker compose |
|---|---:|---:|
| `up -d` | **444 ms** | 1435 ms |
| `up -d`, nothing changed | **11 ms** | 137 ms |
| `down` | **274 ms** | 1583 ms |
| Memory, settled (RSS) | 149 MB runtime + 161 MB containers | 90 MB runtime + 110 MB containers + 132 MB daemons |

With `--init`, kaiten's pid 1 is a small Go process (about 1.7 MB private memory, 10 MB RSS mostly shared with the shim) where Docker uses tini. That accounts for most of the container-memory difference.

## Storage engine (Go microbenchmarks, approximate)

| | throughput |
|---|---:|
| Content-defined chunking (streaming) | 164–231 MB/s |
| Layer ingestion (tar → chunks, parallel compress + write) | 186 MB/s |
| Chunk store put: compressible / random / duplicate | 563 / 332 / 874 MB/s |
| Chunk read: cached / from disk (decompress) | 17 GB/s / 642 MB/s |
| Cold FUSE read of one large file | 715–800 MB/s |
| Merge 5 layers × 5000 entries | 8.3 ms |

## What the benchmarks changed

Running this suite turned up several performance problems, which were fixed before these numbers were taken:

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
