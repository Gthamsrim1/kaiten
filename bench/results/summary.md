# kaiten benchmark results

### footprint

_2026-12-06T15:33Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.7.0_

### Install size

| | MB |
|---|---:|
| kaiten (one binary) | 12.3 |
| docker (docker dockerd containerd containerd-shim-runc-v2 runc docker-proxy docker-init ctr docker-buildx ) | 264.7 |
| docker-rootless (docker dockerd containerd containerd-shim-runc-v2 runc docker-proxy docker-init ctr rootlesskit slirp4netns docker-buildx dockerd-rootless.sh ) | 274.9 |
| podman (podman conmon runc catatonit aardvark-dns netavark netavark-connection-tester netavark-dhcp-proxy-client catatonit podman-testing quadlet rootlessport ) | 113.4 |

### Idle memory (no containers running)

| | RSS MB | processes |
|---|---:|---|
| kaiten | 0 | none |
| docker | 136.6 | containerd, dockerd |
| docker-rootless | 133.5 | containerd, dockerd, exe, rootlesskit, slirp4netns |
| podman | 0.2 | catatonit |

### One idle container (alpine sleep, measured after 12 s)

| | runtime RSS MB | runtime PSS MB | container process RSS MB | daemons grew MB |
|---|---:|---:|---:|---:|
| kaiten (shim, includes the FUSE image server) | 15.4 | 13.9 | 0.9 | 0 |
| docker (containerd-shim) | 17.3 | n/a (root) | 0.9 | 0.4 |
| docker-rootless (containerd-shim) | 17.2 | 15.6 | 1.0 | 2.9 |
| podman (conmon) | 2.0 | 0.4 | 1.0 | 0.0 |

### 10 concurrent containers (alpine sleep, memory measured after 12 s)

| | start all (ms) | runtime MB total | per container MB | stop+remove all (ms) |
|---|---:|---:|---:|---:|
| kaiten (PSS of shims) | 1114 | 55.3 | 5.5 | 27 |
| docker (RSS of runtime processes + daemon growth, plus 147.0 MB of daemons) | 2646 | 182.0 | 18.2 | 220 |
| docker-rootless (PSS of runtime processes + daemon growth, plus 154.1 MB of daemons) | 3375 | 66.6 | 6.7 | 294 |
| podman (PSS of runtime processes + daemon growth, plus 0.2 MB of daemons) | 3106 | 2.7 | 0.3 | 682 |

### pull

_2026-12-06T15:36Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.7.0_

### Cold pull (network-bound; one run each)

| image | kaiten | docker | docker-rootless | podman | kaiten disk after (MB, cumulative) |
|---|---:|---:|---:|---:|---:|
| alpine | 6.0 | 15.5 | 5.6 | 5.1 | 3.9 |
| nginx:alpine | 5.6 | 12.4 | 10.6 | 12.8 | 32.3 |
| python:3-alpine | 9.9 | 18.9 | 9.3 | 3.1 | 46.6 |
| redis:alpine | 8.4 | 22.6 | 13.6 | 10.1 | 84.4 |
| postgres:16-alpine | 16.4 | 25.1 | 26.3 | 25.6 | 195.5 |
| node:22-alpine | 13.0 | 4.5 | 31.2 | 16.5 | 253.3 |
| **total** | 59.4 | 98.9 | 96.6 | 73.3 |  |

### Disk usage for all 6 images

| | MB |
|---|---:|
| uncompressed image size (sum) | 695.1 |
| kaiten on disk (apparent bytes) | 253.3 |
| kaiten on disk (allocated blocks) | 288.6 |
| kaiten chunk objects | 252.4 |
| kaiten layer + image metadata | 0.9 |
| docker, added by these pulls (`system df`, shared layers counted once) | 510.5 |
| docker-rootless, added by these pulls (`system df`, shared layers counted once) | 671.0 |
| podman, added by these pulls (`system df`, shared layers counted once) | 626.6 |

Chunk objects: 14281, layers: 33

### Removing every image and reclaiming space

● freed 265.6 MB · 31 layers, 14281 chunks no longer shared by anything

kaiten rmi + GC of all images: 466 ms; left on disk: 0.0 MB

### coldstart

_2026-12-06T15:42Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.7.0_

### Cold start: the image is not stored (median of 3; time to exit · MB fetched from the registry)

| command | kaiten (gzip) | kaiten (zstd:chunked, lazy) | docker | docker-rootless | podman | nydus |
|---|---:|---:|---:|---:|---:|---:|
| `alpine true` | 346 ms · 3.7 MB | 226 ms · 1.5 MB | 763 ms · 3.7 MB | FAILED | 741 ms · 3.7 MB | 657 ms · 3.7 MB |
| `python -c pass` | 940 ms · 18.8 MB | 589 ms · 6.3 MB | 2240 ms · 18.8 MB | FAILED | 1769 ms · 18.8 MB | 841 ms · 18.7 MB |
| `node -e 0` | 2699 ms · 58.5 MB | 858 ms · 44.5 MB | 4869 ms · 58.6 MB | FAILED | 4103 ms · 58.5 MB | 1005 ms · 54.6 MB |
| read the 124 MB node binary | 2756 ms · 58.5 MB | 692 ms · 44.2 MB | 4482 ms · 58.6 MB | FAILED | 3871 ms · 58.5 MB | 904 ms · 54.6 MB |

Every engine pulls from the same registry on localhost:5001 (bench/nydus-setup.sh), in the
format it reads best: gzip for kaiten (gzip), docker and podman; zstd:chunked for kaiten's
lazy pull; RAFS (nydusify) for nerdctl with the nydus snapshotter. kaiten starts from an
empty store each run and podman from an empty --root; docker has alpine, python, node and
the build suite's bench-df removed under every name first, so no layer is already stored.
Lazy engines keep fetching after the command exits (kaiten's background fill is stopped
between runs), so their MB is what the command itself needed. nydus runs as root through
sudo, whose start-up is included. docker-rootless pulls from inside its own network
namespace, where the host's localhost registry is unreachable, so it shows FAILED.

### lifecycle

_2026-12-06T15:46Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.7.0_

### Latency (ms, mean ± stddev of 10 runs, --network none)

| operation | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| `run --rm --network none alpine true` | 96.4 ± 10.8 | 305.7 ± 14.0 | 332.7 ± 34.9 | 433.9 ± 15.8 |
| `run --rm --network none --init alpine echo hi` | 88.7 ± 8.7 | 317.1 ± 17.4 | 312.7 ± 11.3 | 430.3 ± 25.7 |
| `run --rm --network none python:3-alpine python -c pass` | 270.1 ± 13.8 | 368.3 ± 24.4 | 374.4 ± 48.4 | 480.6 ± 17.6 |
| `run --rm --network none node:22-alpine node -e 0` | 345.4 ± 45.5 | 345.5 ± 11.2 | 440.9 ± 81.8 | 497.5 ± 35.5 |
| `create` (median) | 11 | 102.5 | 100 | 130 |
| `start -a` of `true` (median) | 94.5 | 301.5 | 305 | 279.5 |
| `rm` (median) | 10 | 91 | 85 | 245.5 |
| `exec lcx true` | 21.9 ± 2.2 | 169.2 ± 10.3 | 166.6 ± 8.5 | 247.5 ± 15.6 |
| `ps -a` | 5.8 ± 0.6 | 84.9 ± 3.7 | 88.7 ± 9.7 | 107.9 ± 6.3 |
| `inspect lcx` | 7.8 ± 1.6 | 86.6 ± 7.8 | 84.5 ± 12.0 | 99.3 ± 3.2 |
| `logs lcx` | 6.1 ± 0.4 | 76.6 ± 1.8 | 81.3 ± 7.3 | 137.0 ± 9.0 |
| `images` | 7.8 ± 0.9 | 80.4 ± 1.4 | 81.0 ± 1.7 | 118.8 ± 19.3 |
| `stop` (--init, median of 5) | 27 | 132 | 160 | 286 |
| `pause` + `unpause` (median of 5) | 20 | 195 | 225 | 253 |

### io

_2026-12-06T15:50Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.7.0_

### Inside a container (ms, mean ± stddev of 5)

| operation | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| exec baseline (true) | 20.9 ± 1.7 | 148.4 ± 8.2 | 151.8 ± 6.2 | 236.6 ± 13.4 |
| read 124 MB binary, first time | 347.4 ± 37.5 | 173.8 ± 15.4 | 161.1 ± 8.3 | 252.6 ± 9.5 |
| read 124 MB binary, again | 25.5 ± 0.7 | 165.8 ± 14.9 | 172.2 ± 7.8 | 245.5 ± 13.1 |
| node -e 0, first in container | 249.3 ± 49.9 | 227.6 ± 15.8 | 218.8 ± 8.1 | 272.5 ± 9.4 |
| python imports (json asyncio http email sqlite3), first | 1968.5 ± 134.2 | 1770.3 ± 106.9 | 1816.4 ± 88.6 | 1888.4 ± 74.1 |
| python imports, again | 313.9 ± 5.4 | 374.3 ± 12.6 | 427.1 ± 41.7 | 573.0 ± 102.9 |
| find / (metadata walk), first | 187.5 ± 40.1 | 198.0 ± 9.5 | 234.8 ± 10.9 | 319.1 ± 84.8 |
| find / (metadata walk), again | 108.1 ± 13.6 | 182.8 ± 4.2 | 176.2 ± 10.7 | 244.1 ± 13.3 |
| ls -lR /usr (stat every file) | 123.4 ± 19.5 | 192.8 ± 7.6 | 200.6 ± 17.2 | 260.7 ± 21.2 |
| write 256 MB + fsync (overlay upper) | 304.7 ± 32.5 | 1024.2 ± 884.3 | 439.7 ± 45.3 | 480.3 ± 12.0 |
| create + delete 2000 small files | 203.0 ± 15.5 | 317.6 ± 6.1 | 295.9 ± 15.4 | 408.0 ± 24.6 |
| copy-up: append 1 byte to 124 MB file | 315.4 ± 37.5 | 269.2 ± 14.7 | 287.5 ± 4.5 | 321.5 ± 35.6 |

### build

_2026-12-06T15:54Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.7.0_

### Build time (ms, mean ± stddev of 5, network-bound steps included)

| scenario | kaiten.yml | kaiten build (Dockerfile) | docker build (Dockerfile) | docker-rootless build (Dockerfile) | podman build (Dockerfile) |
|---|---:|---:|---:|---:|---:|
| cold (no build cache, empty pip cache) | 7544.0 ± 279.7 | 7088.6 ± 484.0 | 7163.6 ± 731.5 | 7982.2 ± 1691.2 | 11008.2 ± 858.0 |
| rebuild, nothing changed | 86.2 ± 9.1 | 77.4 ± 6.3 | 492.2 ± 53.7 | 452.0 ± 47.9 | 2405.0 ± 441.6 |
| rebuild, app.py changed | 87.8 ± 4.0 | 89.2 ± 16.8 | 499.8 ± 40.8 | 470.4 ± 30.1 | 2340.8 ± 125.3 |
| rebuild, one of 200 sources changed | 136.6 ± 85.3 | 87.4 ± 9.2 | 634.0 ± 63.9 | 673.2 ± 119.1 | 2537.8 ± 73.8 |
| rebuild, dependency added (pip reruns) | 6782.0 ± 681.8 | 7606.6 ± 636.2 | 6931.6 ± 377.4 | 7687.6 ± 1254.0 | 10848.4 ± 507.6 |

kaiten.yml keeps pip's download cache in a cache volume across builds; the
Dockerfile variant installs with --no-cache-dir for every engine.

### Storage after the builds

| | MB |
|---|---:|
| kaiten store (all images + build cache, allocated) | 335.8 |
| docker images (`system df`) | 427.8 |
| docker build cache (`system df`) | 8.394MB |
| docker-rootless images (`system df`) | 427.8 |
| docker-rootless build cache (`system df`) | 8.394MB |
| podman images (`system df`) | 451.4 |

### dedup

_2026-12-06T16:02Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.7.0_

### Changing a 200 MB file (MB added on disk)

| change | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| v1: create the file | 205.4 | 200.1 | 200.1 | 200.0 |
| v2: append one line | 0.3 | 200.0 | 200.0 | 200.0 |
| v3: overwrite 16 bytes in the middle | 0.2 | 200.2 | 200.2 | 199.5 |

### Startup does not depend on image size (lazy loading)

| `run --rm IMAGE true` (ms) | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| alpine | 89.5 ± 15.5 | 313.3 ± 37.4 | 341.4 ± 34.1 | 437.4 ± 61.4 |
| dd:v2 | 98.5 ± 11.4 | 304.7 ± 24.6 | 330.5 ± 21.6 | 420.8 ± 21.8 |

### transfer

_2026-12-06T16:04Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.7.0_

### python:3-alpine (ms, median of 5; sizes in MB)

| operation | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| commit (50 MB of changes) | 431 | 661 | 676 | 941 |
| save | 571 | 656 | 687 | 553 |
| archive size (MB) | 53.5 | 53.5 | 53.5 | 53.5 |
| load (image already present) | 24 | 187 | 191 | 202 |
| loads the kaiten archive |  | yes | yes | yes |
| push to an empty local registry | 1603 | 4146 | FAILED | 729 |
| push again (layers exist) | 23 | 111 | FAILED | 189 |
| push as zstd:chunked to an empty registry | 1580 |  |  | 6390 |
| pull back from local registry (chunks already stored) | 34 |  |  |  |

docker-rootless runs its daemon in its own network namespace, where
localhost:5000 is not the host's registry, so its push rows can show FAILED.

### compose

_2026-12-06T16:07Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.7.0_

### 5 python services in a chain of `after`/`depends_on` (ms, median of 3)

kaiten network: pod; other engines: their compose tool's default network
(docker compose for docker, podman-compose for podman).

| operation | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| up -d (create + start all) | 413 | 1597 | 1478 | 4495 |
| up -d again (nothing changed) | 14 | 250 | 193 | 1724 |
| memory of the running stack, settled (RSS) | 108.9 MB runtime + 168.6 MB containers | 92.5 MB runtime + 109.9 MB containers, plus 153.5 MB of daemons | 100.9 MB runtime + 112.9 MB containers, plus 158.2 MB of daemons | 10.7 MB runtime + 112.5 MB containers, plus 0.1 MB of daemons |
| down | 171 | 1840 | 1585 | 2257 |

### vfs

_2026-12-06T16:09Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.7.0_

dataset: 301M	/home/gautham/.cache/kaiten-bench-tmp/kaiten-ds.a1nB

```
Benchmark 1: /home/gautham/kaiten/kaiten vfs --repo kaiten-data import /home/gautham/.cache/kaiten-bench-tmp/kaiten-ds.a1nB
  Time (mean ± σ):     11.018 s ±  0.326 s    [User: 3.584 s, System: 2.252 s]
VFS objects: 4122, repository: 312M
Benchmark 1: /home/gautham/kaiten/kaiten import /home/gautham/.cache/kaiten-bench-tmp/kaiten-ds.a1nB bench-data
  Time (mean ± σ):     281.5 ms ±  11.5 ms    [User: 3113.1 ms, System: 183.0 ms]
Image store: 310M
VFS objects after one import: 4122, after two: 4122 (added 0)
Image chunks after one import: 4122, after two: 4122 (added 0)
Benchmark 1: /home/gautham/kaiten/kaiten run --rm --network none alpine true
  Time (mean ± σ):      86.0 ms ±  10.7 ms    [User: 42.2 ms, System: 49.7 ms]
Benchmark 2: /home/gautham/kaiten/kaiten run --rm --network none lazy-big true
  Time (mean ± σ):     104.4 ms ±   9.1 ms    [User: 50.3 ms, System: 58.6 ms]
```

### micro

_2026-12-06T16:12Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.7.0_

```
pkg: github.com/Gthamsrim1/kaiten/internal/chunk
BenchmarkSplit64KB-16              	    1665	    744577 ns/op	  88.02 MB/s	   89003 B/op	     116 allocs/op
BenchmarkSplit1MB-16               	     100	  11679484 ns/op	  89.78 MB/s	 1381315 B/op	    1606 allocs/op
BenchmarkSplit10MB-16              	      10	 110490778 ns/op	  94.90 MB/s	16672864 B/op	   16052 allocs/op
BenchmarkSplit100MB-16             	       1	1119179677 ns/op	  93.69 MB/s	172756032 B/op	  160324 allocs/op
BenchmarkSplit1MBRandom-16         	     100	  11890850 ns/op	  88.18 MB/s	 1381942 B/op	    1631 allocs/op
BenchmarkSplit1MBRepeated-16       	     100	  12076773 ns/op	  86.83 MB/s	 1222848 B/op	    1036 allocs/op
BenchmarkSplit1MBZeroes-16         	      97	  12147548 ns/op	  86.32 MB/s	 2050240 B/op	    4112 allocs/op
BenchmarkSplit1MBAlternating-16    	     103	  11072152 ns/op	  94.70 MB/s	 1222850 B/op	    1036 allocs/op
BenchmarkSplit1MBSequential-16     	     100	  11102887 ns/op	  94.44 MB/s	 1222850 B/op	    1036 allocs/op
BenchmarkStream16MB-16             	      12	  90571873 ns/op	 185.24 MB/s	 1747933 B/op	       2 allocs/op
BenchmarkBuzhashRoll-16            	225902698	         5.440 ns/op	 183.81 MB/s	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/chunk	16.953s
pkg: github.com/Gthamsrim1/kaiten/internal/cas
BenchmarkPutCompressible-16    	    8286	    131119 ns/op	 499.82 MB/s	     689 B/op	       5 allocs/op
BenchmarkPutRandom-16          	     812	   1378273 ns/op	  47.55 MB/s	  149996 B/op	      34 allocs/op
BenchmarkPutDuplicate-16       	   13497	     88029 ns/op	 744.49 MB/s	     624 B/op	       5 allocs/op
BenchmarkReadAtCached-16       	  249249	      5226 ns/op	12540.70 MB/s	      18 B/op	       0 allocs/op
BenchmarkReadAtFromDisk-16     	   13611	     86956 ns/op	 753.67 MB/s	     785 B/op	      11 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/cas	13.232s
pkg: github.com/Gthamsrim1/kaiten/internal/layer
BenchmarkFromTar-16          	       7	 144713938 ns/op	 143.30 MB/s	25544506 B/op	   24456 allocs/op
BenchmarkMerge5x5000-16      	     132	   8909082 ns/op	 3133339 B/op	   54209 allocs/op
BenchmarkSaveLoad20000-16    	      75	  14830994 ns/op	 6557395 B/op	   21215 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/layer	6.534s
pkg: github.com/Gthamsrim1/kaiten/internal/content
BenchmarkMemoryRead-16             	 6442980	       188.8 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWrite-16            	 3337710	       326.5 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWriteAppend-16      	 1857800	       646.4 ns/op	     331 B/op	       0 allocs/op
BenchmarkMemorySize-16             	24260797	        52.85 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryReadParallel-16     	 3791502	       316.0 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWriteParallel-16    	 3743330	       342.9 ns/op	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/content	11.252s
pkg: github.com/Gthamsrim1/kaiten/internal/tree
BenchmarkCreateFile-16            	  496430	      3035 ns/op	     696 B/op	       5 allocs/op
BenchmarkCreateDirectory-16       	  498034	      2643 ns/op	     655 B/op	       4 allocs/op
BenchmarkDeleteFile-16            	 2109493	       576.7 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_10-16             	 4399444	       258.2 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_1000-16           	 4263637	       268.7 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_10000-16          	 4209794	       289.3 ns/op	       0 B/op	       0 allocs/op
BenchmarkReaddir_10-16            	 1087088	      1187 ns/op	     448 B/op	       2 allocs/op
BenchmarkReaddir_1000-16          	   15535	     86737 ns/op	   40992 B/op	       2 allocs/op
BenchmarkReaddir_10000-16         	    1605	    648576 ns/op	  401440 B/op	       2 allocs/op
BenchmarkCreateFileParallel-16    	  531234	      2845 ns/op	     686 B/op	       5 allocs/op
BenchmarkRename-16                	 1000000	      1146 ns/op	      48 B/op	       3 allocs/op
BenchmarkRenameMove-16            	 2225706	       515.9 ns/op	      32 B/op	       2 allocs/op
BenchmarkFileRead-16              	 4007337	       294.3 ns/op	      24 B/op	       1 allocs/op
BenchmarkFileWrite-16             	 3251149	       371.4 ns/op	      64 B/op	       2 allocs/op
BenchmarkFileGetattr-16           	25646917	        41.78 ns/op	       0 B/op	       0 allocs/op
BenchmarkFileAppendPattern-16     	 3364417	       370.7 ns/op	     138 B/op	       2 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/tree	38.977s
pkg: github.com/Gthamsrim1/kaiten/internal/node
BenchmarkGetNode-16    	1000000000	         0.3923 ns/op	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/node	0.443s
```

