# kaiten benchmark results

### footprint

_2026-11-29T10:51Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.2.0_

### Install size

| | MB |
|---|---:|
| kaiten (one static binary) | 8.9 |
| docker (docker dockerd containerd containerd-shim-runc-v2 runc docker-proxy docker-init ctr docker-buildx ) | 264.7 |

### Idle memory (no containers running)

| | RSS MB |
|---|---:|
| kaiten | 0 (no daemon) |
| docker (dockerd + containerd) | 117.7 |

### One idle container (alpine sleep)

| | runtime RSS MB | runtime PSS MB | container process RSS MB |
|---|---:|---:|---:|
| kaiten (shim, includes the FUSE image server) | 17.3 | 15.7 | 0.9 |
| docker (containerd-shim; daemons grew 0.4 MB) | 19.0 | n/a (root) | 0.9 |

### 10 concurrent containers (alpine sleep)

| | start all (ms) | runtime RSS MB total | per container MB | stop+remove all (ms) |
|---|---:|---:|---:|---:|
| kaiten (PSS of shims) | 894 | 93.6 | 9.4 | 526 |
| docker (RSS of shims + daemon growth, plus 126.5 MB of daemons) | 3030 | 184.3 | 18.4 | 200 |

### pull

_2026-11-29T10:51Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.2.0_

### Cold pull (network-bound; one run each)

| image | kaiten s | docker s | kaiten disk after (MB, cumulative) |
|---|---:|---:|---:|
| alpine | 5.5 | 7.4 | 3.8 |
| nginx:alpine | 14.6 | 19.7 | 28.7 |
| python:3-alpine | 12.3 | 3.4 | 43.0 |
| redis:alpine | 22.5 | 25.5 | 80.6 |
| postgres:16-alpine | 43.8 | 64.4 | 191.8 |
| node:22-alpine | 35.1 | 37.9 | 248.6 |
| **total** | 133.8 | 158.3 | |

### Disk usage for all 6 images

| | MB |
|---|---:|
| uncompressed image size (sum) | 689.2 |
| kaiten on disk (apparent bytes) | 248.6 |
| kaiten on disk (allocated blocks) | 281.4 |
| kaiten chunk objects | 247.8 |
| kaiten layer + image metadata | 0.8 |
| docker (`docker system df`, shared layers counted once) | 742.6 |

Chunk objects: 14115, layers: 31

### Removing every image and reclaiming space

Reclaimed 260.7MB (30 layers, 14115 chunks)

kaiten rmi + GC of all images: 211 ms; left on disk: 0.0 MB

### lifecycle

_2026-11-29T10:56Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.2.0_

### Latency (ms, mean ± stddev of 10 runs, --network none)

| operation | kaiten | docker |
|---|---:|---:|
| `run --rm --network none alpine true` | 73.3 ± 8.4 | 261.1 ± 9.8 |
| `run --rm --network none --init alpine echo hi` | 82.9 ± 23.4 | 289.7 ± 33.7 |
| `run --rm --network none python:3-alpine python -c pass` | 230.4 ± 51.1 | 364.5 ± 78.2 |
| `run --rm --network none node:22-alpine node -e 0` | 684.4 ± 161.4 | 327.5 ± 41.4 |
| `create` (median) | 8 | 88 |
| `start -a` of `true` (median) | 67.5 | 248.5 |
| `rm` (median) | 8 | 78 |
| `exec lcx true` | 8.4 ± 0.7 | 173.8 ± 46.9 |
| `ps -a` | 4.9 ± 0.3 | 79.8 ± 11.5 |
| `inspect lcx` | 8.9 ± 0.7 | 83.9 ± 21.7 |
| `logs lcx` | 8.5 ± 0.8 | 90.8 ± 23.0 |
| `images` | 8.4 ± 1.0 | 88.0 ± 19.1 |
| `stop` (--init, median of 5) | 59 | 137 |
| `pause` + `unpause` (median of 5) | 14 | 182 |

### io

_2026-11-29T10:57Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.2.0_

### Inside a container (ms, mean ± stddev of 5)

| operation | kaiten | docker |
|---|---:|---:|
| exec baseline (true) | 8.0 ± 0.2 | 180.7 ± 47.6 |
| read 124 MB binary, first time | 367.0 ± 68.7 | 171.5 ± 17.7 |
| read 124 MB binary, again | 17.4 ± 1.2 | 155.6 ± 9.1 |
| node -e 0, first in container | 584.5 ± 70.9 | 254.4 ± 62.3 |
| python imports (json asyncio http email sqlite3), first | 1765.0 ± 138.6 | 1571.6 ± 191.9 |
| python imports, again | 265.1 ± 35.5 | 373.8 ± 45.5 |
| find / (metadata walk), first | 148.7 ± 69.8 | 220.7 ± 64.2 |
| find / (metadata walk), again | 55.8 ± 3.5 | 173.9 ± 13.1 |
| ls -lR /usr (stat every file) | 91.8 ± 39.4 | 184.2 ± 15.0 |
| write 256 MB + fsync (overlay upper) | 165.8 ± 8.9 | 381.6 ± 36.9 |
| create + delete 2000 small files | 60.5 ± 2.7 | 288.7 ± 35.5 |
| copy-up: append 1 byte to 124 MB file | 311.2 ± 26.9 | 388.3 ± 338.1 |

### build

_2026-11-29T12:31Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.2.0_

### Build time (ms, one run each, network-bound steps included)

| scenario | kaiten.yml | kaiten build (Dockerfile) | docker build (Dockerfile) |
|---|---:|---:|---:|
| cold (no build cache, empty pip cache) | 5855 | 7074 | 6567 |
| rebuild, nothing changed | 54 | 55 | 394 |
| rebuild, app.py changed | 59 | 57 | 421 |
| rebuild, one of 200 sources changed | 59 | 61 | 508 |
| rebuild, dependency added (pip reruns) | 5656 | 6043 | 5726 |

kaiten.yml keeps pip's download cache in a cache volume across builds; the
Dockerfile variant installs with --no-cache-dir and so does docker.

### Storage after the builds

| | MB |
|---|---:|
| kaiten store (all images + build cache, allocated) | 52.9 |
| docker images (`docker system df`) | 819.1 |
| docker build cache (`docker system df`) | 662.7MB |

### dedup

_2026-11-29T11:00Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.2.0_

### Changing a 200 MB file (MB added on disk)

| change | kaiten | docker |
|---|---:|---:|
| v1: create the file | 205.2 | 199.7 |
| v2: append one line | 0.2 | 200.3 |
| v3: overwrite 16 bytes in the middle | 0.3 | 200.3 |

### Startup does not depend on image size (lazy loading)

| `run --rm IMAGE true` (ms) | kaiten | docker |
|---|---:|---:|
| alpine | 66.5 ± 8.9 | 297.9 ± 40.9 |
| dd:v2 | 79.6 ± 9.4 | 256.0 ± 3.5 |

### transfer

_2026-11-29T11:00Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.2.0_

### python:3-alpine (ms, one run each; sizes in MB)

| operation | kaiten | docker |
|---|---:|---:|
| commit (50 MB of changes) | 290 | 289 |
| save | 459 | 519 |
| archive size (MB) | 53.5 | 53.5 |
| load (image already present) | 17 | 133 |
| docker load of the kaiten archive works |  | yes |
| push to local registry | 1802 | 3175 |
| push again (layers exist) | 35 | 81 |
| pull back from local registry (chunks already stored) | 20 | n/a |

### compose

_2026-11-29T11:01Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.2.0_

### 5 python services in a chain of `after`/`depends_on` (ms, median of 3)

kaiten network: host (pasta not installed); docker: default bridge network.

| operation | kaiten | docker compose |
|---|---:|---:|
| up -d (create + start all) | 444 | 1435 |
| up -d again (nothing changed) | 11 | 137 |
| memory of the running stack, settled (RSS) | 148.7 MB runtime + 160.9 MB containers (PSS: 107.0 + 122.4) | 89.8 MB runtime + 109.8 MB containers, plus 131.8 MB of daemons |
| down | 274 | 1583 |

### vfs

_2026-11-29T11:01Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.2.0_

dataset: 300M	/tmp/claude-1000/-home-gautham-kaiten/f5bbfaeb-1f54-4b91-82fd-d5eb9192286a/scratchpad/kaiten-ds.dkoY

```
Benchmark 1: /home/gautham/kaiten/kaiten vfs --repo kaiten-data import /tmp/claude-1000/-home-gautham-kaiten/f5bbfaeb-1f54-4b91-82fd-d5eb9192286a/scratchpad/kaiten-ds.dkoY
  Time (mean ± σ):      3.460 s ±  0.178 s    [User: 2.805 s, System: 0.702 s]
VFS objects: 4168, repository: 311M
Benchmark 1: /home/gautham/kaiten/kaiten import /tmp/claude-1000/-home-gautham-kaiten/f5bbfaeb-1f54-4b91-82fd-d5eb9192286a/scratchpad/kaiten-ds.dkoY bench-data
  Time (mean ± σ):      1.608 s ±  0.235 s    [User: 1.524 s, System: 0.100 s]
Image store: 309M
VFS objects after one import: 4168, after two: 4168 (added 0)
Image chunks after one import: 4168, after two: 4168 (added 0)
Benchmark 1: /home/gautham/kaiten/kaiten run --rm --network none alpine true
  Time (mean ± σ):      84.4 ms ±  17.3 ms    [User: 39.8 ms, System: 47.8 ms]
Benchmark 2: /home/gautham/kaiten/kaiten run --rm --network none lazy-big true
  Time (mean ± σ):      86.7 ms ±  18.7 ms    [User: 42.8 ms, System: 44.4 ms]
```

### micro

_2026-11-29T11:03Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.2.0_

```
pkg: github.com/Gthamsrim1/kaiten/internal/chunk
BenchmarkSplit64KB-16              	    1513	    833372 ns/op	  78.64 MB/s	   89792 B/op	     114 allocs/op
BenchmarkSplit1MB-16               	     110	  11888619 ns/op	  88.20 MB/s	 1385200 B/op	    1612 allocs/op
BenchmarkSplit10MB-16              	      12	 100564663 ns/op	 104.27 MB/s	16673216 B/op	   16050 allocs/op
BenchmarkSplit100MB-16             	       1	1018211810 ns/op	 102.98 MB/s	172763976 B/op	  160554 allocs/op
BenchmarkSplit1MBRandom-16         	     100	  13575569 ns/op	  77.24 MB/s	 1385154 B/op	    1588 allocs/op
BenchmarkSplit1MBRepeated-16       	     100	  10009098 ns/op	 104.76 MB/s	 1222852 B/op	    1036 allocs/op
BenchmarkSplit1MBZeroes-16         	     100	  10776234 ns/op	  97.30 MB/s	 2050244 B/op	    4112 allocs/op
BenchmarkSplit1MBAlternating-16    	     100	  10794630 ns/op	  97.14 MB/s	 1222849 B/op	    1036 allocs/op
BenchmarkSplit1MBSequential-16     	      63	  16379476 ns/op	  64.02 MB/s	 1222848 B/op	    1036 allocs/op
BenchmarkStream16MB-16             	      14	 102593223 ns/op	 163.53 MB/s	 1498244 B/op	       2 allocs/op
BenchmarkBuzhashRoll-16            	266666448	         4.641 ns/op	 215.45 MB/s	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/chunk	17.080s
pkg: github.com/Gthamsrim1/kaiten/internal/cas
BenchmarkPutCompressible-16    	    8944	    116420 ns/op	 562.93 MB/s	     798 B/op	       5 allocs/op
BenchmarkPutRandom-16          	    5845	    197236 ns/op	 332.27 MB/s	  150590 B/op	      31 allocs/op
BenchmarkPutDuplicate-16       	   15518	     74956 ns/op	 874.32 MB/s	     720 B/op	       5 allocs/op
BenchmarkReadAtCached-16       	  267091	      3862 ns/op	16970.86 MB/s	      16 B/op	       0 allocs/op
BenchmarkReadAtFromDisk-16     	   14685	    102113 ns/op	 641.80 MB/s	     944 B/op	      11 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/cas	11.604s
pkg: github.com/Gthamsrim1/kaiten/internal/layer
BenchmarkFromTar-16          	      10	 111637301 ns/op	 185.75 MB/s	21805590 B/op	   28502 allocs/op
BenchmarkMerge5x5000-16      	     146	   8278841 ns/op	 3129227 B/op	   54156 allocs/op
BenchmarkSaveLoad20000-16    	     110	   9871592 ns/op	 6375885 B/op	   20874 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/layer	5.752s
pkg: github.com/Gthamsrim1/kaiten/internal/content
BenchmarkMemoryRead-16             	12097605	        99.57 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWrite-16            	 7228761	       165.2 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWriteAppend-16      	 4107114	       450.5 ns/op	     365 B/op	       0 allocs/op
BenchmarkMemorySize-16             	40512730	        28.63 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryReadParallel-16     	 4448640	       246.6 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWriteParallel-16    	 7460773	       159.2 ns/op	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/content	8.753s
pkg: github.com/Gthamsrim1/kaiten/internal/tree
BenchmarkCreateFile-16            	  917508	      1699 ns/op	     664 B/op	       5 allocs/op
BenchmarkCreateDirectory-16       	 1000000	      1546 ns/op	     655 B/op	       4 allocs/op
BenchmarkDeleteFile-16            	 3646126	       415.8 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_10-16             	 7563228	       144.2 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_1000-16           	 8593780	       148.4 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_10000-16          	 8325348	       142.8 ns/op	       0 B/op	       0 allocs/op
BenchmarkReaddir_10-16            	 1922511	       640.8 ns/op	     448 B/op	       2 allocs/op
BenchmarkReaddir_1000-16          	   25228	     47382 ns/op	   40992 B/op	       2 allocs/op
BenchmarkReaddir_10000-16         	    1881	    746395 ns/op	  401440 B/op	       2 allocs/op
BenchmarkCreateFileParallel-16    	  608763	      2151 ns/op	     666 B/op	       5 allocs/op
BenchmarkRename-16                	 1601485	      1003 ns/op	     152 B/op	       4 allocs/op
BenchmarkRenameMove-16            	 2781934	       416.1 ns/op	      32 B/op	       2 allocs/op
BenchmarkFileRead-16              	 4845573	       245.7 ns/op	      24 B/op	       1 allocs/op
BenchmarkFileWrite-16             	 3384909	       355.0 ns/op	      64 B/op	       2 allocs/op
BenchmarkFileGetattr-16           	32841964	        38.49 ns/op	       0 B/op	       0 allocs/op
BenchmarkFileAppendPattern-16     	 2979998	       474.7 ns/op	     131 B/op	       2 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/tree	45.230s
pkg: github.com/Gthamsrim1/kaiten/internal/node
BenchmarkGetNode-16    	1000000000	         0.3158 ns/op	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/node	0.400s
```

