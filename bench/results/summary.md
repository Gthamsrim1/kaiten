# kaiten benchmark results

### footprint

_2026-12-02T14:25Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.4.0_

### Install size

| | MB |
|---|---:|
| kaiten (one binary) | 9.2 |
| docker (docker dockerd containerd containerd-shim-runc-v2 runc docker-proxy docker-init ctr docker-buildx ) | 264.7 |
| docker-rootless (docker dockerd containerd containerd-shim-runc-v2 runc docker-proxy docker-init ctr rootlesskit slirp4netns docker-buildx dockerd-rootless.sh ) | 274.9 |
| podman (podman conmon runc catatonit aardvark-dns netavark netavark-connection-tester netavark-dhcp-proxy-client catatonit podman-testing quadlet rootlessport ) | 113.4 |

### Idle memory (no containers running)

| | RSS MB | processes |
|---|---:|---|
| kaiten | 0 | none |
| docker | 148.7 | containerd, dockerd |
| docker-rootless | 190.5 | containerd, dockerd, exe, rootlesskit, slirp4netns |
| podman | 0.7 | catatonit |

### One idle container (alpine sleep, measured after 12 s)

| | runtime RSS MB | runtime PSS MB | container process RSS MB | daemons grew MB |
|---|---:|---:|---:|---:|
| kaiten (shim, includes the FUSE image server) | 13.6 | 8.6 | 0.9 | 0 |
| docker (containerd-shim) | 21.1 | n/a (root) | 0.9 | 0.4 |
| docker-rootless (containerd-shim) | 21.0 | 19.4 | 1.0 | 0.6 |
| podman (conmon) | 2.1 | 0.4 | 1.0 | 0.0 |

### 10 concurrent containers (alpine sleep, memory measured after 12 s)

| | start all (ms) | runtime MB total | per container MB | stop+remove all (ms) |
|---|---:|---:|---:|---:|
| kaiten (PSS of shims) | 774 | 51.1 | 5.1 | 65 |
| docker (RSS of runtime processes + daemon growth, plus 162.8 MB of daemons) | 2216 | 212.4 | 21.2 | 184 |
| docker-rootless (PSS of runtime processes + daemon growth, plus 202.2 MB of daemons) | 2358 | 89.9 | 9.0 | 187 |
| podman (PSS of runtime processes + daemon growth, plus 0.7 MB of daemons) | 2384 | 2.8 | 0.3 | 477 |

### pull

_2026-12-02T13:02Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.4.0_

### Cold pull (network-bound; one run each)

| image | kaiten | docker | docker-rootless | podman | kaiten disk after (MB, cumulative) |
|---|---:|---:|---:|---:|---:|
| alpine | 3.0 | 4.5 | 4.4 | 4.0 | 3.8 |
| nginx:alpine | 5.5 | 15.8 | 10.1 | 7.5 | 28.7 |
| python:3-alpine | 5.0 | 14.8 | 4.6 | 8.3 | 43.0 |
| redis:alpine | 8.0 | 12.4 | 16.7 | 10.3 | 80.6 |
| postgres:16-alpine | 12.5 | 16.7 | 20.9 | 15.0 | 191.8 |
| node:22-alpine | 6.8 | 12.2 | 13.9 | 10.6 | 248.6 |
| **total** | 40.8 | 76.4 | 70.6 | 55.7 |  |

### Disk usage for all 6 images

| | MB |
|---|---:|
| uncompressed image size (sum) | 689.3 |
| kaiten on disk (apparent bytes) | 248.6 |
| kaiten on disk (allocated blocks) | 283.4 |
| kaiten chunk objects | 247.8 |
| kaiten layer + image metadata | 0.8 |
| docker, added by these pulls (`system df`, shared layers counted once) | 606.0 |
| docker-rootless, added by these pulls (`system df`, shared layers counted once) | 606.0 |
| podman, added by these pulls (`system df`, shared layers counted once) | 665.9 |

Chunk objects: 14115, layers: 31

### Removing every image and reclaiming space

● freed 260.7 MB · 30 layers, 14115 chunks no longer shared by anything

kaiten rmi + GC of all images: 364 ms; left on disk: 0.0 MB

### lifecycle

_2026-12-02T14:27Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.4.0_

### Latency (ms, mean ± stddev of 10 runs, --network none)

| operation | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| `run --rm --network none alpine true` | 86.9 ± 7.5 | 260.3 ± 11.6 | 276.5 ± 12.3 | 370.7 ± 12.4 |
| `run --rm --network none --init alpine echo hi` | 81.6 ± 6.7 | 249.3 ± 12.1 | 274.5 ± 10.3 | 373.8 ± 7.9 |
| `run --rm --network none python:3-alpine python -c pass` | 212.6 ± 18.1 | 321.0 ± 46.2 | 319.0 ± 22.0 | 396.4 ± 8.3 |
| `run --rm --network none node:22-alpine node -e 0` | 254.3 ± 8.4 | 293.8 ± 18.4 | 309.5 ± 10.7 | 406.6 ± 13.0 |
| `create` (median) | 10 | 84 | 84.5 | 101.5 |
| `start -a` of `true` (median) | 84.5 | 235 | 251.5 | 224.5 |
| `rm` (median) | 7 | 70.5 | 70 | 224.5 |
| `exec lcx true` | 14.2 ± 0.6 | 131.1 ± 11.5 | 140.4 ± 7.7 | 213.8 ± 8.2 |
| `ps -a` | 4.8 ± 0.3 | 65.5 ± 2.6 | 64.5 ± 1.3 | 78.5 ± 2.1 |
| `inspect lcx` | 4.7 ± 0.2 | 64.1 ± 3.0 | 63.9 ± 0.7 | 85.8 ± 4.3 |
| `logs lcx` | 5.0 ± 0.4 | 65.6 ± 2.6 | 64.2 ± 1.5 | 116.1 ± 10.6 |
| `images` | 32.0 ± 1.2 | 84.7 ± 14.5 | 118.2 ± 24.8 | 121.7 ± 28.5 |
| `stop` (--init, median of 5) | 59 | 122 | 144 | 237 |
| `pause` + `unpause` (median of 5) | 16 | 174 | 223 | 242 |

### io

_2026-12-02T14:55Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.4.0_

### Inside a container (ms, mean ± stddev of 5)

| operation | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| exec baseline (true) | 15.2 ± 0.8 | 139.1 ± 20.3 | 144.9 ± 4.8 | 228.2 ± 17.3 |
| read 124 MB binary, first time | 271.1 ± 18.4 | 144.0 ± 12.5 | 141.7 ± 7.7 | 203.9 ± 8.8 |
| read 124 MB binary, again | 22.9 ± 1.6 | 142.0 ± 9.2 | 143.5 ± 7.5 | 216.1 ± 18.5 |
| node -e 0, first in container | 187.6 ± 12.3 | 182.9 ± 6.8 | 173.8 ± 11.8 | 251.1 ± 19.0 |
| python imports (json asyncio http email sqlite3), first | 1643.5 ± 43.7 | 1341.0 ± 37.3 | 1389.6 ± 71.0 | 1412.7 ± 55.1 |
| python imports, again | 244.9 ± 12.6 | 317.1 ± 27.9 | 315.2 ± 10.5 | 380.3 ± 14.4 |
| find / (metadata walk), first | 145.0 ± 8.4 | 169.3 ± 9.1 | 166.7 ± 3.8 | 215.7 ± 24.6 |
| find / (metadata walk), again | 85.3 ± 10.8 | 163.9 ± 14.8 | 158.8 ± 8.5 | 239.7 ± 27.8 |
| ls -lR /usr (stat every file) | 98.7 ± 16.2 | 158.4 ± 13.1 | 160.7 ± 12.1 | 235.3 ± 20.4 |
| write 256 MB + fsync (overlay upper) | 254.6 ± 11.8 | 344.7 ± 16.0 | 336.9 ± 15.7 | 707.5 ± 11.9 |
| create + delete 2000 small files | 165.6 ± 8.4 | 260.4 ± 12.6 | 268.1 ± 6.4 | 363.8 ± 23.4 |
| copy-up: append 1 byte to 124 MB file | 248.3 ± 31.3 | 227.4 ± 8.9 | 252.0 ± 48.7 | 321.4 ± 49.3 |

### build

_2026-12-02T14:33Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.4.0_

### Build time (ms, one run each, network-bound steps included)

| scenario | kaiten.yml | kaiten build (Dockerfile) | docker build (Dockerfile) | docker-rootless build (Dockerfile) | podman build (Dockerfile) |
|---|---:|---:|---:|---:|---:|
| cold (no build cache, empty pip cache) | 5774 | 5654 | 5535 | 4887 | 7455 |
| rebuild, nothing changed | 84 | 70 | 394 | 366 | 1760 |
| rebuild, app.py changed | 73 | 72 | 380 | 365 | 1834 |
| rebuild, one of 200 sources changed | 79 | 68 | 506 | 754 | 2246 |
| rebuild, dependency added (pip reruns) | 5412 | 5830 | 5550 | 5408 | 7959 |

kaiten.yml keeps pip's download cache in a cache volume across builds; the
Dockerfile variant installs with --no-cache-dir for every engine.

### Storage after the builds

| | MB |
|---|---:|
| kaiten store (all images + build cache, allocated) | 122.4 |
| docker images (`system df`) | 358.6 |
| docker build cache (`system df`) | 734MB |
| docker-rootless images (`system df`) | 290.1 |
| docker-rootless build cache (`system df`) | 645.9MB |
| podman images (`system df`) | 302.4 |

### dedup

_2026-12-02T14:34Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.4.0_

### Changing a 200 MB file (MB added on disk)

| change | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| v1: create the file | 205.4 | 200.0 | 200.0 | 200.0 |
| v2: append one line | 0.4 | 200.0 | 200.0 | 200.0 |
| v3: overwrite 16 bytes in the middle | 0.2 | 199.8 | 200.0 | 200.1 |

### Startup does not depend on image size (lazy loading)

| `run --rm IMAGE true` (ms) | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| alpine | 81.0 ± 5.9 | 250.1 ± 16.6 | 277.5 ± 22.5 | 386.3 ± 20.9 |
| dd:v2 | 92.5 ± 7.1 | 254.9 ± 15.3 | 285.6 ± 17.6 | 374.1 ± 16.3 |

### transfer

_2026-12-02T14:35Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.4.0_

### python:3-alpine (ms, one run each; sizes in MB)

| operation | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| commit (50 MB of changes) | 303 | 787 | 780 | 725 |
| save | 433 | 883 | 921 | 690 |
| archive size (MB) | 53.5 | 53.5 | 53.5 | 53.5 |
| load (image already present) | 79 | 142 | 164 | 159 |
| loads the kaiten archive |  | yes | yes | yes |
| push to local registry | 1761 | 3194 | FAILED | 658 |
| push again (layers exist) | 20 | 84 | FAILED | 243 |
| pull back from local registry (chunks already stored) | 121 |  |  |  |

docker-rootless runs its daemon in its own network namespace, where
localhost:5000 is not the host's registry, so its push rows can show FAILED.

### compose

_2026-12-02T14:36Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.4.0_

### 5 python services in a chain of `after`/`depends_on` (ms, median of 3)

kaiten network: pod; other engines: their compose tool's default network
(docker compose for docker, podman-compose for podman).

| operation | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| up -d (create + start all) | 253 | 1187 | 1221 | 3461 |
| up -d again (nothing changed) | 10 | 142 | 148 | 1305 |
| memory of the running stack, settled (RSS) | 115.7 MB runtime + 160.4 MB containers | 102.4 MB runtime + 110.3 MB containers, plus 174.4 MB of daemons | 105.0 MB runtime + 110.4 MB containers, plus 203.2 MB of daemons | 10.3 MB runtime + 110.1 MB containers, plus 0.7 MB of daemons |
| down | 131 | 1591 | 1471 | 1900 |

### vfs

_2026-12-02T14:38Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.4.0_

dataset: 301M	/home/gautham/.cache/kaiten-bench-tmp/kaiten-ds.L0ck

```
Benchmark 1: /home/gautham/kaiten/kaiten vfs --repo kaiten-data import /home/gautham/.cache/kaiten-bench-tmp/kaiten-ds.L0ck
  Time (mean ± σ):      9.849 s ±  0.888 s    [User: 2.740 s, System: 1.841 s]
VFS objects: 4117, repository: 311M
Benchmark 1: /home/gautham/kaiten/kaiten import /home/gautham/.cache/kaiten-bench-tmp/kaiten-ds.L0ck bench-data
  Time (mean ± σ):      1.295 s ±  0.057 s    [User: 1.235 s, System: 0.061 s]
Image store: 310M
VFS objects after one import: 4117, after two: 4117 (added 0)
Image chunks after one import: 4117, after two: 4117 (added 0)
Benchmark 1: /home/gautham/kaiten/kaiten run --rm --network none alpine true
  Time (mean ± σ):      87.9 ms ±  12.4 ms    [User: 31.4 ms, System: 41.0 ms]
Benchmark 2: /home/gautham/kaiten/kaiten run --rm --network none lazy-big true
  Time (mean ± σ):      91.0 ms ±   9.0 ms    [User: 39.4 ms, System: 39.9 ms]
```

### micro

_2026-12-02T14:41Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.4.0_

```
pkg: github.com/Gthamsrim1/kaiten/internal/chunk
BenchmarkSplit64KB-16              	    2050	    529153 ns/op	 123.85 MB/s	   89474 B/op	     107 allocs/op
BenchmarkSplit1MB-16               	     132	   9879553 ns/op	 106.14 MB/s	 1386058 B/op	    1631 allocs/op
BenchmarkSplit10MB-16              	      10	 100869086 ns/op	 103.95 MB/s	16667520 B/op	   15952 allocs/op
BenchmarkSplit100MB-16             	       2	 806706072 ns/op	 129.98 MB/s	172746020 B/op	  160445 allocs/op
BenchmarkSplit1MBRandom-16         	     133	   9188732 ns/op	 114.12 MB/s	 1382244 B/op	    1599 allocs/op
BenchmarkSplit1MBRepeated-16       	     133	   8398225 ns/op	 124.86 MB/s	 1222849 B/op	    1036 allocs/op
BenchmarkSplit1MBZeroes-16         	     130	   9139658 ns/op	 114.73 MB/s	 2050241 B/op	    4112 allocs/op
BenchmarkSplit1MBAlternating-16    	     139	   8957764 ns/op	 117.06 MB/s	 1222849 B/op	    1036 allocs/op
BenchmarkSplit1MBSequential-16     	     141	   8371702 ns/op	 125.25 MB/s	 1222850 B/op	    1036 allocs/op
BenchmarkStream16MB-16             	      16	  67018791 ns/op	 250.34 MB/s	 1310978 B/op	       2 allocs/op
BenchmarkBuzhashRoll-16            	286346700	         4.452 ns/op	 224.62 MB/s	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/chunk	21.619s
pkg: github.com/Gthamsrim1/kaiten/internal/cas
BenchmarkPutCompressible-16    	   11100	    106967 ns/op	 612.67 MB/s	     675 B/op	       5 allocs/op
BenchmarkPutRandom-16          	     807	   1624701 ns/op	  40.34 MB/s	  150117 B/op	      32 allocs/op
BenchmarkPutDuplicate-16       	   17718	     68835 ns/op	 952.08 MB/s	     624 B/op	       5 allocs/op
BenchmarkReadAtCached-16       	  368424	      3693 ns/op	17748.10 MB/s	      12 B/op	       0 allocs/op
BenchmarkReadAtFromDisk-16     	   16596	     72592 ns/op	 902.79 MB/s	     884 B/op	      11 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/cas	13.667s
pkg: github.com/Gthamsrim1/kaiten/internal/layer
BenchmarkFromTar-16          	       9	 117352896 ns/op	 176.71 MB/s	22667564 B/op	   28556 allocs/op
BenchmarkMerge5x5000-16      	     152	   7899990 ns/op	 3128213 B/op	   54136 allocs/op
BenchmarkSaveLoad20000-16    	     106	  10990201 ns/op	 6424971 B/op	   20905 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/layer	5.645s
pkg: github.com/Gthamsrim1/kaiten/internal/content
BenchmarkMemoryRead-16             	12225920	        90.93 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWrite-16            	 7411221	       164.1 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWriteAppend-16      	 6888871	       246.0 ns/op	     341 B/op	       0 allocs/op
BenchmarkMemorySize-16             	45574150	        24.56 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryReadParallel-16     	 4628468	       280.3 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWriteParallel-16    	 6857197	       156.4 ns/op	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/content	8.451s
pkg: github.com/Gthamsrim1/kaiten/internal/tree
BenchmarkCreateFile-16            	  917388	      1319 ns/op	     666 B/op	       5 allocs/op
BenchmarkCreateDirectory-16       	  980485	      1295 ns/op	     657 B/op	       4 allocs/op
BenchmarkDeleteFile-16            	 4126044	       382.0 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_10-16             	 8183174	       148.1 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_1000-16           	 9139396	       129.7 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_10000-16          	 8848766	       131.6 ns/op	       0 B/op	       0 allocs/op
BenchmarkReaddir_10-16            	 1990980	       616.7 ns/op	     448 B/op	       2 allocs/op
BenchmarkReaddir_1000-16          	   24482	     46725 ns/op	   40992 B/op	       2 allocs/op
BenchmarkReaddir_10000-16         	    2145	    555435 ns/op	  401440 B/op	       2 allocs/op
BenchmarkCreateFileParallel-16    	  642838	      1752 ns/op	     658 B/op	       5 allocs/op
BenchmarkRename-16                	 1742508	       859.0 ns/op	     138 B/op	       4 allocs/op
BenchmarkRenameMove-16            	 2965495	       428.9 ns/op	      32 B/op	       2 allocs/op
BenchmarkFileRead-16              	 5202250	       229.1 ns/op	      24 B/op	       1 allocs/op
BenchmarkFileWrite-16             	 3891349	       296.4 ns/op	      64 B/op	       2 allocs/op
BenchmarkFileGetattr-16           	34286796	        31.59 ns/op	       0 B/op	       0 allocs/op
BenchmarkFileAppendPattern-16     	 4438969	       273.7 ns/op	     134 B/op	       2 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/tree	38.405s
pkg: github.com/Gthamsrim1/kaiten/internal/node
BenchmarkGetNode-16    	1000000000	         0.2728 ns/op	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/node	0.309s
```

