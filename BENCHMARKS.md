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
[Kaiten vs Docker and Podman](#kaiten-vs-docker-and-podman-v040) below.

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
# Kaiten vs Docker and Podman (v0.4.0)

Every engine ran on the same machine: Kali Linux, kernel 7.1.5, 16 CPUs, Go 1.26.7. The engines are Docker 28.5.2 with containerd and BuildKit (`docker`), the same Docker in rootless mode (`docker-rootless`), and Podman 5.8.6 with podman-compose 1.6.0 (`podman`). Pasta networking and `newuidmap` are installed. Raw results are in `bench/results/`.

The pull and image-disk figures come from a cold run of `COLD_PULL=1 bench/run_all.sh`, in which no engine had the test images or any build cache at the start, and every engine pulled from Docker Hub anonymously. All other suites were run again after the read-path and memory changes described [below](#changes-since-v032), with every engine measured in the same pass. The io suite was then run once more on its own, because a busy machine made its first pass noisy for every engine.

**All stores are on the same ext4 disk.** kaiten's store, temporary stores, build contexts and datasets live under `~/.cache`. Docker's store is in `/var/lib/docker`, and rootless Docker's and Podman's stores are under `~/.local/share`.

> **Correction.** Figures published for v0.2.0–v0.3.1 were measured with kaiten's store and temporary files in `/tmp`, which is tmpfs (RAM) on the test machine, while Docker's store was on ext4. That favoured kaiten in disk-heavy tests. Every figure since v0.3.2 was measured with all stores on ext4.

The in-container I/O times include the cost of `exec` itself. That is about 15 ms for kaiten, about 140 ms for Docker and rootless Docker, and 228 ms for Podman.

## Summary

| | kaiten | Docker | rootless Docker | Podman |
|---|---:|---:|---:|---:|
| Install size | **9.2 MB** | 264.7 MB | 274.9 MB | 113.4 MB |
| Idle memory (no containers) | **0** | 148.7 MB | 190.5 MB | 0.7 MB |
| 10 idle containers: runtime memory, settled | 51.1 MB | 212.4 MB + 162.8 MB daemons | 89.9 MB + 202.2 MB daemons | **2.8 MB** + 0.7 MB |
| 6 common alpine images on disk | **283 MB** | 606 MB | 606 MB | 666 MB |
| Cold pull of those 6 images | **40.8 s** | 76.4 s | 70.6 s | 55.7 s |
| `run --rm alpine true` | **87 ms** | 260 ms | 277 ms | 371 ms |
| `exec` / `ps` / `inspect` | **14 / 5 / 5 ms** | 131 / 66 / 64 ms | 140 / 65 / 64 ms | 214 / 79 / 86 ms |
| Rebuild after a source change | **68–79 ms** | 380–506 ms | 365–754 ms | 1834–2246 ms |
| One-line change to a 200 MB file | **0.2–0.4 MB** stored | 200 MB | 200 MB | 200 MB |
| `up -d` of 5 services / `down` | **253 / 131 ms** | 1187 / 1591 ms | 1221 / 1471 ms | 3461 / 1900 ms |
| `run node -e 0` (124 MB binary, cold) | **254 ms** | 294 ms | 310 ms | 407 ms |
| Copy-up: append 1 byte to a 124 MB file | 248 ms | **227 ms** | 252 ms | 321 ms |
| First full read of a 124 MB file | 271 ms | 144 ms | **142 ms** | 204 ms |

The other engines still win the first full read of a large file in a fresh container. Their layers are plain files that are already in the host's page cache, while kaiten decompresses the file's chunks the first time a container reads it. kaiten pushes large files into the page cache in parallel as soon as they are opened, so programs that map a large binary, like `node`, now start as fast as on Docker. Podman uses the least memory per container: its `conmon` is a small C program, while kaiten's shim is a Go process that also serves the image.

## Footprint

| | kaiten | Docker | rootless Docker | Podman |
|---|---:|---:|---:|---:|
| Binaries | **9.2 MB** (one file) | 264.7 MB | 274.9 MB | 113.4 MB |
| Daemons, idle (RSS) | **none** | 148.7 MB | 190.5 MB | 0.7 MB (catatonit) |
| One idle container: runtime RSS / PSS | 13.6 / 8.6 MB (shim + FUSE image server) | 21.1 MB / n/a, daemons +0.4 MB | 21.0 / 19.4 MB, daemons +0.6 MB | **2.1 / 0.4 MB** (conmon) |
| 10 containers: start all | **774 ms** | 2216 ms | 2358 ms | 2384 ms |
| 10 containers: runtime memory | 51.1 MB PSS | 212.4 MB RSS | 89.9 MB PSS | **2.8 MB** PSS |
| 10 containers: `rm -f` all | **65 ms** | 184 ms | 187 ms | 477 ms |

Memory is read 12 seconds after the containers start, for every engine, as the compose suite already did. Twelve seconds covers kaiten's idle trim. The shim checks every 5 seconds whether it has read any image data, and after a full 5-second period without reads it returns its memory to the system, so a shim that has just started its container settles within 10 seconds. Docker and Podman don't change much over that time. Read 1 second after start, before the trim, one shim uses 16.3 MB PSS and 10 shims use 88.0 MB, 8.8 MB each. `SETTLE` changes the wait.

Docker's runtime memory is RSS, because its processes run as root. The rootless engines' figures are PSS, so shared pages are split between processes. Each engine's memory includes what its daemons grew by.

## Images: pull and disk

alpine, nginx:alpine, python:3-alpine, redis:alpine, postgres:16-alpine and node:22-alpine. Every engine started cold, and the engines took turns pulling each image (seconds, one run, network-bound).

| image | kaiten | Docker | rootless Docker | Podman |
|---|---:|---:|---:|---:|
| alpine | **3.0** | 4.5 | 4.4 | 4.0 |
| nginx:alpine | **5.5** | 15.8 | 10.1 | 7.5 |
| python:3-alpine | 5.0 | 14.8 | **4.6** | 8.3 |
| redis:alpine | **8.0** | 12.4 | 16.7 | 10.3 |
| postgres:16-alpine | **12.5** | 16.7 | 20.9 | 15.0 |
| node:22-alpine | **6.8** | 12.2 | 13.9 | 10.6 |
| **total** | **40.8** | 76.4 | 70.6 | 55.7 |

| | kaiten | Docker | rootless Docker | Podman |
|---|---:|---:|---:|---:|
| On disk (`system df` for the other engines) | **249 MB apparent / 283 MB allocated** | 606 MB | 606 MB | 666 MB |
| `rmi` all + garbage collection | 364 ms, 0 bytes left | | | |

All six images uncompress to 689 MB. kaiten stores them in 36% of that, using chunk-level deduplication across images plus zstd. Layer and image metadata take 0.8 MB. Pull times depend on the network and vary between runs.

## Container lifecycle (ms, mean ± stddev of 10, `--network none`)

| | kaiten | Docker | rootless Docker | Podman |
|---|---:|---:|---:|---:|
| `run --rm alpine true` | **87 ± 8** | 260 ± 12 | 277 ± 12 | 371 ± 12 |
| `run --rm --init alpine echo hi` | **82 ± 7** | 249 ± 12 | 275 ± 10 | 374 ± 8 |
| `run --rm python:3-alpine python -c pass` | **213 ± 18** | 321 ± 46 | 319 ± 22 | 396 ± 8 |
| `run --rm node:22-alpine node -e 0` | **254 ± 8** | 294 ± 18 | 310 ± 11 | 407 ± 13 |
| `create` / `start -a` / `rm` (median) | **10 / 85 / 7** | 84 / 235 / 71 | 85 / 252 / 70 | 102 / 225 / 225 |
| `exec true` | **14** | 131 | 140 | 214 |
| `ps -a`, `inspect`, `logs` | **5** | 64–66 | 64–65 | 79–116 |
| `images` | **32** | 85 | 118 | 122 |
| `stop` (with --init), `pause`+`unpause` | **59, 16** | 122, 174 | 144, 223 | 237, 242 |

## Filesystem inside a container (ms, mean ± stddev of 5, including exec)

| | kaiten | Docker | rootless Docker | Podman |
|---|---:|---:|---:|---:|
| `exec true` (included in every row) | **15** | 139 | 145 | 228 |
| Read 124 MB binary, first in a fresh container | 271 | 144 | **142** | 204 |
| Read it again | **23** | 142 | 144 | 216 |
| `node -e 0`, first in a fresh container | 188 | 183 | **174** | 251 |
| Python stdlib imports, first | 1644 | **1341** | 1390 | 1413 |
| Python stdlib imports, again | **245** | 317 | 315 | 380 |
| `find /`, first | **145** | 169 | 167 | 216 |
| `find /`, again | **85** | 164 | 159 | 240 |
| `ls -lR /usr` | **99** | 158 | 161 | 235 |
| Write 256 MB + fsync | **255** | 345 | 337 | 708 |
| Create + delete 2000 files | **166** | 260 | 268 | 364 |
| Copy-up: append 1 byte to a 124 MB file | 248 | **227** | 252 | 321 |

## Builds (ms, one run each)

The same Python app, 200 source files plus an 8 MB asset. kaiten builds it from a kaiten.yml and from a Dockerfile; every other engine builds the Dockerfile.

| | kaiten.yml | kaiten (Dockerfile) | Docker | rootless Docker | Podman |
|---|---:|---:|---:|---:|---:|
| Cold | 5774 | 5654 | 5535 | **4887** | 7455 |
| Rebuild, nothing changed | 84 | **70** | 394 | 366 | 1760 |
| Rebuild, app.py changed | 73 | **72** | 380 | 365 | 1834 |
| Rebuild, one of 200 sources changed | 79 | **68** | 506 | 754 | 2246 |
| Rebuild, dependency added (pip reruns) | 5412 | 5830 | 5550 | **5408** | 7959 |

Steps that run `pip` are bound by the network and Python. After all the builds, kaiten's whole store was 122 MB. Docker reported 359 MB of images plus 734 MB of build cache, rootless Docker 290 MB plus 646 MB, and Podman 302 MB of images.

## Deduplication: changing a 200 MB file

| | kaiten | Docker | rootless Docker | Podman |
|---|---:|---:|---:|---:|
| Create the file | 205.4 MB | 200.0 MB | 200.0 MB | 200.0 MB |
| Append one line | **0.4 MB** | 200.0 MB | 200.0 MB | 200.0 MB |
| Overwrite 16 bytes in the middle | **0.2 MB** | 199.8 MB | 200.0 MB | 200.1 MB |
| `run --rm true` on alpine / on the 200 MB image | **81 / 93 ms** | 250 / 255 ms | 278 / 286 ms | 386 / 374 ms |

The other engines copy the whole changed file into a new layer, while kaiten stores only the chunks that differ. No engine's startup time depends on image size.

## Transfer (python:3-alpine, ms)

| | kaiten | Docker | rootless Docker | Podman |
|---|---:|---:|---:|---:|
| `commit` (50 MB of changes) | **303** | 787 | 780 | 725 |
| `save` (53.5 MB archive for every engine) | **433** | 883 | 921 | 690 |
| `load`, image already present | **79** | 142 | 164 | 159 |
| `push` to a local registry | 1761 | 3194 | n/a | **658** |
| `push` again | **20** | 84 | n/a | 243 |
| `pull` back what was pushed | 121 | | | |

Rootless Docker's daemon runs in its own network namespace, where `localhost:5000` isn't the host's registry, so its pushes couldn't run. Archives are interchangeable: Docker and Podman both load kaiten's, and `kaiten load` reads `docker save` output, including Docker 25+'s OCI-layout form.

## Multi-service projects: 5 Python services chained with after / depends_on (ms, median of 3)

| | kaiten up/down | docker compose | rootless docker compose | podman-compose |
|---|---:|---:|---:|---:|
| `up -d` | **253** | 1187 | 1221 | 3461 |
| `up -d`, nothing changed | **10** | 142 | 148 | 1305 |
| `down` | **131** | 1591 | 1471 | 1900 |
| Runtime memory, settled (RSS) | 115.7 MB | 102.4 MB + 174.4 MB daemons | 105.0 MB + 203.2 MB daemons | **10.3 MB** + 0.7 MB |
| Container memory (RSS) | 160.4 MB | **110.3 MB** | 110.4 MB | 110.1 MB |

kaiten's runtime memory includes the pod's pasta process, which provides the stack's network. With `--init`, kaiten's pid 1 is a small Go process, while the other engines use tini. That accounts for most of the difference in container memory.

## Storage engine (Go microbenchmarks, approximate)

| | throughput |
|---|---:|
| Content-defined chunking (streaming) | 250 MB/s |
| Layer ingestion (tar → chunks, parallel compress + write) | 177 MB/s |
| Chunk store put: compressible / random / duplicate | 613 / 40 / 952 MB/s |
| Chunk read: cached / from disk (decompress) | 17.7 GB/s / 903 MB/s |
| Merge 5 layers × 5000 entries | 7.9 ms |

## Import and lazy startup (300 × 1 MB random files)

| | |
|---|---:|
| `kaiten import` of the 300 MB directory as an image | 1.30 s |
| Chunks added by importing it a second time | 0 |
| `run --rm true` on alpine / on the 300 MB image | 88 / 91 ms |

## Changes since v0.3.2

**Reads of large files.** In v0.4.0, `node -e 0` in a fresh container took 552 ms, against Docker's 183 ms, and appending a byte to the 124 MB binary took 507 ms. Each container mounts its own image filesystem, so nothing it decompresses is cached for the next container. The kernel also asks a FUSE filesystem for 128 KB at a time, one or two requests in flight. Two changes fixed most of it:

- **Page-cache fill.** When a file of 8–512 MB is opened, the shim decompresses it in parallel on up to 8 workers and pushes it straight into the kernel's page cache. Each read the kernel still sends moves the fill to just ahead of the reader, so the two don't wait on each other.
- **Go memory limit.** The shim's soft memory limit was 48 MB, low enough that the garbage collector ran almost constantly while decompressing. It is now 96 MB. 64 MB wasn't enough.

| fresh container, via `exec` (ms) | before | after |
|---|---:|---:|
| `node -e 0` | 552 | **188** |
| Copy-up: append 1 byte to a 124 MB file | 507 | **248** |
| Read the 124 MB binary, first time | 347 | **271** |

**Shim memory.** Most of a shim's memory was Transparent Huge Pages, not data: the Go heap held about 7 MB, but on a system with THP set to `always` (Debian's default) it was backed by 2 MB pages and occupied 20 MB. The shim now turns THP off for itself, and kaiten's init turns it back on before running the container's command, so container processes keep the system default. zstd decoders now sit in a pool that an idle shim releases. The idle trim collects garbage twice, so buffers that Go keeps through one collection are freed too. A settled idle shim now uses 8.6 MB PSS on its own, and about 5 MB each when 10 are running. In the run before these changes, read 1 second after start, they used 23.3 MB and 21.4 MB.

**Other changes**, measured by running v0.3.2 and v0.4.0 one after the other on the same machine and store:

- **`exec` costs about 6 ms more** (8.6 → 14.4 ms). It now runs through a small helper that gives the exec'd process the container's seccomp filter and capability set. In v0.3.2, exec'd processes kept every capability and had no seccomp filter.
- **Chunk writes are fsynced.** Every chunk and metadata file is flushed to disk before it is used, so a crash can't leave a truncated chunk behind. That cuts chunk store put throughput for random data from 308 to about 40 MB/s. Pulls are still the fastest of the four engines.
- **`rm -f` of 10 containers** went from 533 ms to 64 ms.
- The v0.3.2 figure of 100.7 MB for 10 containers' shims couldn't be reproduced: the v0.3.2 binary measured 212–224 MB on this machine, the same as v0.4.0 before the memory work above.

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
COLD_PULL=1 bench/run_all.sh              # cold pulls: removes the six pull images from every engine first
bench/run_all.sh io build                 # selected suites
ENGINES="podman" bench/run_all.sh         # compare with a subset of docker, docker-rootless, podman
```

Temporary files go to `$BENCH_TMP` (default `~/.cache/kaiten-bench-tmp`). Keep it on the same filesystem as the other engines' stores. A full cold run makes roughly 60–80 Docker Hub requests; to run it anonymously, point `DOCKER_CONFIG` at a directory holding `{"auths":{}}` plus links to `~/.docker/contexts` and `~/.docker/cli-plugins`, and `REGISTRY_AUTH_FILE` at an empty auth file.
