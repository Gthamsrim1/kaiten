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
[Kaiten vs Docker and Podman](#kaiten-vs-docker-and-podman-v070) below.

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
# Kaiten vs Docker and Podman (v0.7.0)

Every engine ran on the same machine on 2026-12-06: Kali Linux, kernel 7.1.5, 16 CPUs, Go 1.26.7. The engines are Docker 28.5.2 with containerd and BuildKit (`docker`), the same Docker in rootless mode (`docker-rootless`), and Podman 5.8.6 with podman-compose 1.6.0 (`podman`). Pasta networking and `newuidmap` are installed. The cold start section also compares nerdctl 2.4.3 with the nydus snapshotter v0.16.1 and nydusd v2.4.6 on containerd 2.1.9 (`nydus`). Raw results are in `bench/results/`.

All suites ran in one pass of `bench/run_all.sh`, and kaiten v0.6.3 then ran the same suites on its own for the comparison under [Changes in v0.7.0](#changes-in-v070). This machine was slower on this day than when v0.4.0 was measured, for every engine: Docker started 10 containers in 2646 ms, against 2216 ms then. Compare figures within a table, not with older versions of this page.

**All stores are on the same ext4 disk.** kaiten's store, temporary stores, build contexts and datasets live under `~/.cache`. Docker's store is in `/var/lib/docker`, and rootless Docker's and Podman's stores are under `~/.local/share`.

> **Correction.** Figures published for v0.2.0–v0.3.1 were measured with kaiten's store and temporary files in `/tmp`, which is tmpfs (RAM) on the test machine, while Docker's store was on ext4. That favoured kaiten in disk-heavy tests. Every figure since v0.3.2 was measured with all stores on ext4.

The in-container I/O times include the cost of `exec` itself. That is about 21 ms for kaiten, about 150 ms for Docker and rootless Docker, and 237 ms for Podman.

## Summary

| | kaiten | Docker | rootless Docker | Podman |
|---|---:|---:|---:|---:|
| Install size | **12.3 MB** | 264.7 MB | 274.9 MB | 113.4 MB |
| Idle memory (no containers) | **0** | 136.6 MB | 133.5 MB | 0.2 MB |
| 10 idle containers: runtime memory, settled | 55.3 MB | 182.0 MB + 147.0 MB daemons | 66.6 MB + 154.1 MB daemons | **2.7 MB** + 0.2 MB |
| 6 common alpine images on disk | **253 MB** | 511 MB | 671 MB | 627 MB |
| Cold pull of those 6 images | **59.4 s** | 98.9 s | 96.6 s | 73.3 s |
| Cold `run node -e 0`, image not stored | **858 ms** (lazy) | 4869 ms | n/a | 4103 ms |
| `run --rm alpine true` | **96 ms** | 306 ms | 333 ms | 434 ms |
| `exec` / `ps` / `inspect` | **22 / 6 / 8 ms** | 169 / 85 / 87 ms | 167 / 89 / 85 ms | 248 / 108 / 99 ms |
| Rebuild after a source change | **87–137 ms** | 500–634 ms | 470–673 ms | 2341–2538 ms |
| One-line change to a 200 MB file | **0.2–0.3 MB** stored | 200 MB | 200 MB | 200 MB |
| `up -d` of 5 services / `down` | **413 / 171 ms** | 1597 / 1840 ms | 1478 / 1585 ms | 4495 / 2257 ms |
| `run node -e 0`, image stored | **345 ms** | 346 ms | 441 ms | 498 ms |
| Copy-up: append 1 byte to a 124 MB file | 315 ms | **269 ms** | 288 ms | 322 ms |
| First full read of a 124 MB file | 347 ms | 174 ms | **161 ms** | 253 ms |

The cold `run` row is for an image that isn't stored yet, pulled from a registry on the same machine; see [Cold start](#cold-start-running-an-image-that-isnt-stored). The other engines still win the first full read of a large file in a fresh container. Their layers are plain files that are already in the host's page cache, while kaiten decompresses the file's chunks the first time a container reads it. Podman uses the least memory per container: its `conmon` is a small C program, while kaiten's shim is a Go process that also serves the image.

## Cold start: running an image that isn't stored

Time until `run --rm` of the command has exited, and MB fetched from the registry, median of 3. Every engine pulls from the same registry on `localhost:5001`, in the format it reads best (set up by `bench/nydus-setup.sh`). kaiten (gzip), Docker and Podman read the gzip images. kaiten (lazy) reads the same images pushed by `podman push --compression-format zstd:chunked`, and nydus reads them converted with `nydusify`. Before each run, kaiten starts from an empty store, Podman from an empty `--root` and nydus with an empty blob cache, and Docker has the images removed.

| | kaiten (gzip) | kaiten (lazy, zstd:chunked) | Docker | Podman | nydus |
|---|---:|---:|---:|---:|---:|
| `alpine true` | 346 ms · 3.7 MB | **226 ms** · 1.5 MB | 763 ms · 3.7 MB | 741 ms · 3.7 MB | 657 ms · 3.7 MB |
| `python -c pass` | 940 ms · 18.8 MB | **589 ms** · 6.3 MB | 2240 ms · 18.8 MB | 1769 ms · 18.8 MB | 841 ms · 18.7 MB |
| `node -e 0` | 2699 ms · 58.5 MB | **858 ms** · 44.5 MB | 4869 ms · 58.6 MB | 4103 ms · 58.5 MB | 1005 ms · 54.6 MB |
| Read the 124 MB node binary | 2756 ms · 58.5 MB | **692 ms** · 44.2 MB | 4482 ms · 58.6 MB | 3871 ms · 58.5 MB | 904 ms · 54.6 MB |

kaiten (lazy) and nydus both start the container before the image is downloaded and fetch files as they are read. kaiten fetches each layer's table of contents (a few hundred kB), starts the container, and fetches the chunks a read needs in ranges of up to 1 MB, checking each against its digest. Files of 1 MB or more are fetched in full, 8 ranges at a time, as soon as they are opened. A detached `kaiten __fill` completes the image in the background, which the benchmark stops between runs. nydus is configured to prefetch the whole image in the background as soon as it starts, so its MB includes data the command never read. Its runs go through `sudo`, whose start-up is included. Rootless Docker's daemon runs in its own network namespace, where the host's `localhost` registry is unreachable, so it is left out.

Without lazy loading, kaiten (gzip) starts a cold container in 42–61% of the time Docker takes and 47–71% of Podman's, because it decompresses and stores layers in parallel and starts the container from its store without unpacking files.

## Footprint

| | kaiten | Docker | rootless Docker | Podman |
|---|---:|---:|---:|---:|
| Binaries | **12.3 MB** (one file) | 264.7 MB | 274.9 MB | 113.4 MB |
| Daemons, idle (RSS) | **none** | 136.6 MB | 133.5 MB | 0.2 MB (catatonit) |
| One idle container: runtime RSS / PSS | 15.4 / 13.9 MB (shim + FUSE image server) | 17.3 MB / n/a, daemons +0.4 MB | 17.2 / 15.6 MB, daemons +2.9 MB | **2.0 / 0.4 MB** (conmon) |
| 10 containers: start all | **1114 ms** | 2646 ms | 3375 ms | 3106 ms |
| 10 containers: runtime memory | 55.3 MB PSS | 182.0 MB RSS | 66.6 MB PSS | **2.7 MB** PSS |
| 10 containers: `rm -f` all | **27 ms** | 220 ms | 294 ms | 682 ms |

Memory is read 12 seconds after the containers start, for every engine, as the compose suite does. Twelve seconds covers kaiten's idle trim: the shim returns its memory to the system after a full 5-second period without image reads. Docker's runtime memory is RSS, because its processes run as root. The rootless engines' figures are PSS, so shared pages are split between processes. Each engine's memory includes what its daemons grew by.

Starting 10 containers varies from run to run. Seven rounds of it, run straight after the suite with kaiten v0.4.0, v0.6.3 and v0.7.0 taking turns, took 825–993 ms for v0.7.0 (median 866), 818–985 ms for v0.6.3 (median 944) and 831–1010 ms for v0.4.0 (median 919).

## Images: pull and disk

alpine, nginx:alpine, python:3-alpine, redis:alpine, postgres:16-alpine and node:22-alpine. Every engine started without these images, and the engines took turns pulling each one from Docker Hub (seconds, one run, network-bound).

| image | kaiten | Docker | rootless Docker | Podman |
|---|---:|---:|---:|---:|
| alpine | 6.0 | 15.5 | 5.6 | **5.1** |
| nginx:alpine | **5.6** | 12.4 | 10.6 | 12.8 |
| python:3-alpine | 9.9 | 18.9 | 9.3 | **3.1** |
| redis:alpine | **8.4** | 22.6 | 13.6 | 10.1 |
| postgres:16-alpine | **16.4** | 25.1 | 26.3 | 25.6 |
| node:22-alpine | 13.0 | **4.5** | 31.2 | 16.5 |
| **total** | **59.4** | 98.9 | 96.6 | 73.3 |

| | kaiten | Docker | rootless Docker | Podman |
|---|---:|---:|---:|---:|
| On disk (`system df` for the other engines) | **253 MB apparent / 289 MB allocated** | 511 MB | 671 MB | 627 MB |
| `rmi` all + garbage collection | 466 ms, 0 bytes left | | | |

All six images uncompress to 695 MB. kaiten stores them in 36% of that, using chunk-level deduplication across images plus zstd. Layer and image metadata take 0.9 MB. Pull times depend on Docker Hub and vary widely between runs; the [cold start](#cold-start-running-an-image-that-isnt-stored) table uses a local registry instead.

## Container lifecycle (ms, mean ± stddev of 10, `--network none`)

| | kaiten | Docker | rootless Docker | Podman |
|---|---:|---:|---:|---:|
| `run --rm alpine true` | **96 ± 11** | 306 ± 14 | 333 ± 35 | 434 ± 16 |
| `run --rm --init alpine echo hi` | **89 ± 9** | 317 ± 17 | 313 ± 11 | 430 ± 26 |
| `run --rm python:3-alpine python -c pass` | **270 ± 14** | 368 ± 24 | 374 ± 48 | 481 ± 18 |
| `run --rm node:22-alpine node -e 0` | **345 ± 46** | 346 ± 11 | 441 ± 82 | 498 ± 36 |
| `create` / `start -a` / `rm` (median) | **11 / 95 / 10** | 103 / 302 / 91 | 100 / 305 / 85 | 130 / 280 / 246 |
| `exec true` | **22** | 169 | 167 | 248 |
| `ps -a`, `inspect`, `logs` | **6–8** | 77–87 | 81–89 | 99–137 |
| `images` | **8** | 80 | 81 | 119 |
| `stop` (with --init), `pause`+`unpause` | **27, 20** | 132, 195 | 160, 225 | 286, 253 |

## Filesystem inside a container (ms, mean ± stddev of 5, including exec)

| | kaiten | Docker | rootless Docker | Podman |
|---|---:|---:|---:|---:|
| `exec true` (included in every row) | **21** | 148 | 152 | 237 |
| Read 124 MB binary, first in a fresh container | 347 | 174 | **161** | 253 |
| Read it again | **26** | 166 | 172 | 246 |
| `node -e 0`, first in a fresh container | 249 | 228 | **219** | 273 |
| Python stdlib imports, first | 1969 | **1770** | 1816 | 1888 |
| Python stdlib imports, again | **314** | 374 | 427 | 573 |
| `find /`, first | **188** | 198 | 235 | 319 |
| `find /`, again | **108** | 183 | 176 | 244 |
| `ls -lR /usr` | **123** | 193 | 201 | 261 |
| Write 256 MB + fsync | **305** | 1024 | 440 | 480 |
| Create + delete 2000 files | **203** | 318 | 296 | 408 |
| Copy-up: append 1 byte to a 124 MB file | 315 | **269** | 288 | 322 |

Docker's 256 MB write took about 2 s in its first two runs and 364–388 ms in the other three.

## Builds (ms, mean of 5)

The same Python app, 200 source files plus an 8 MB asset. kaiten builds it from a kaiten.yml and from a Dockerfile; every other engine builds the Dockerfile.

| | kaiten.yml | kaiten (Dockerfile) | Docker | rootless Docker | Podman |
|---|---:|---:|---:|---:|---:|
| Cold | 7544 | 7089 | **7164** | 7982 | 11008 |
| Rebuild, nothing changed | 86 | **77** | 492 | 452 | 2405 |
| Rebuild, app.py changed | **88** | 89 | 500 | 470 | 2341 |
| Rebuild, one of 200 sources changed | 137 | **87** | 634 | 673 | 2538 |
| Rebuild, dependency added (pip reruns) | **6782** | 7607 | 6932 | 7688 | 10848 |

Steps that run `pip` are bound by the network and Python.

## Deduplication: changing a 200 MB file

| | kaiten | Docker | rootless Docker | Podman |
|---|---:|---:|---:|---:|
| Create the file | 205.4 MB | 200.1 MB | 200.1 MB | 200.0 MB |
| Append one line | **0.3 MB** | 200.0 MB | 200.0 MB | 200.0 MB |
| Overwrite 16 bytes in the middle | **0.2 MB** | 200.2 MB | 200.2 MB | 199.5 MB |
| `run --rm true` on alpine / on the 200 MB image | **90 / 99 ms** | 313 / 305 ms | 341 / 331 ms | 437 / 421 ms |

The other engines copy the whole changed file into a new layer, while kaiten stores only the chunks that differ. No engine's startup time depends on image size.

## Transfer (python:3-alpine, ms, median of 5)

| | kaiten | Docker | rootless Docker | Podman |
|---|---:|---:|---:|---:|
| `commit` (50 MB of changes) | **431** | 661 | 676 | 941 |
| `save` (53.5 MB archive for every engine) | 571 | 656 | 687 | **553** |
| `load`, image already present | **24** | 187 | 191 | 202 |
| `push` to a local registry | 1603 | 4146 | n/a | **729** |
| `push` again | **23** | 111 | n/a | 189 |
| `push` as zstd:chunked | **1580** | | | 6390 |
| `pull` back what was pushed | 34 | | | |

Rootless Docker's daemon runs in its own network namespace, where `localhost:5000` isn't the host's registry, so its pushes couldn't run. Docker can't push zstd:chunked. Archives are interchangeable: Docker and Podman both load kaiten's, and `kaiten load` reads `docker save` output, including Docker 25+'s OCI-layout form.

## Multi-service projects: 5 Python services chained with after / depends_on (ms, median of 3)

| | kaiten up/down | docker compose | rootless docker compose | podman-compose |
|---|---:|---:|---:|---:|
| `up -d` | **413** | 1597 | 1478 | 4495 |
| `up -d`, nothing changed | **14** | 250 | 193 | 1724 |
| `down` | **171** | 1840 | 1585 | 2257 |
| Runtime memory, settled (RSS) | 108.9 MB | 92.5 MB + 153.5 MB daemons | 100.9 MB + 158.2 MB daemons | **10.7 MB** + 0.1 MB |
| Container memory (RSS) | 168.6 MB | **109.9 MB** | 112.9 MB | 112.5 MB |

kaiten's runtime memory includes the pod's pasta process, which provides the stack's network. With `--init`, kaiten's pid 1 is a small Go process, while the other engines use tini. That accounts for most of the difference in container memory.

## Storage engine (Go microbenchmarks, approximate)

| | throughput |
|---|---:|
| Content-defined chunking (streaming) | 185 MB/s |
| Layer ingestion (tar → chunks, parallel compress + write) | 143 MB/s |
| Chunk store put: compressible / random / duplicate | 500 / 48 / 744 MB/s |
| Chunk read: cached / from disk (decompress) | 12.5 GB/s / 754 MB/s |
| Merge 5 layers × 5000 entries | 8.9 ms |

## Import and lazy startup (300 × 1 MB random files)

| | |
|---|---:|
| `kaiten import` of the 300 MB directory as an image | 0.28 s |
| Chunks added by importing it a second time | 0 |
| `run --rm true` on alpine / on the 300 MB image | 86 / 104 ms |

## Changes in v0.7.0

kaiten v0.6.3 ran the same suites straight after v0.7.0, on the same machine and registry.

**Cold start.** `run`, `create` and `up` start zstd:chunked images lazily, and a background `kaiten __fill` completes them ([ADR 0001](docs/adr/0001-lazy-pull.md)). Gzip layers decompress in their own goroutine, ahead of chunking. Pulls of podman's zstd:chunked layers used to fall back to a full download every time, and now work.

| cold start, image not stored | v0.6.3 gzip | v0.6.3 zstd:chunked | v0.7.0 gzip | v0.7.0 zstd:chunked (lazy) |
|---|---:|---:|---:|---:|
| `alpine true` | 317 ms | 299 ms | 346 ms | **226 ms** |
| `python -c pass` | failed | 1072 ms | 940 ms | **589 ms** |
| `node -e 0` | 3522 ms | 2547 ms | 2699 ms | **858 ms** |
| Read the 124 MB node binary | 3395 ms | 2598 ms | 2756 ms | **692 ms** |

v0.6.3 failed one of its three gzip `python -c pass` runs, and four more attempts afterwards all succeeded. v0.7.0 fixes a race in the chunk store (a `sync.WaitGroup` reused while layers were flushed concurrently) that could crash a pull, which may have been the cause.

**Everything else is unchanged.** Rows that differed between the two runs were run again with the versions alternating (20 runs of each `run`, 9 of `stop`, 7 of copy-up), and all were within noise. `run python -c pass`: 264–286 ms for v0.6.3 against 269–283 ms. `run node -e 0`: 333–357 against 346–356 ms. Copy-up: median 324 against 322 ms. `stop`: median 14 against 16 ms. One idle shim: 14.2 against 14.1 MB PSS.

**New:** `kaiten push --compression zstd:chunked` ([ADR 0003](docs/adr/0003-push-zstd-chunked.md)), and `d` to detach and `w` to watch background pulls from an attached `run` or `up` ([ADR 0002](docs/adr/0002-attach-keys.md)).

## Changes in v0.4.0 (since v0.3.2)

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
bench/run_all.sh coldstart                # cold starts from a local registry, with nydus if it is set up
bench/run_all.sh io build                 # selected suites
ENGINES="podman" bench/run_all.sh         # compare with a subset of docker, docker-rootless, podman
```

The cold start suite needs `podman` and `nydusify` to fill its registry, and root setup for nydus; see [bench/README.md](bench/README.md#nydus).

Temporary files go to `$BENCH_TMP` (default `~/.cache/kaiten-bench-tmp`). Keep it on the same filesystem as the other engines' stores. A full cold run makes roughly 60–80 Docker Hub requests; to run it anonymously, point `DOCKER_CONFIG` at a directory holding `{"auths":{}}` plus links to `~/.docker/contexts` and `~/.docker/cli-plugins`, and `REGISTRY_AUTH_FILE` at an empty auth file.
