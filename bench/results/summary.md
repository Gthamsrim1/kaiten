# kaiten benchmark results

### footprint

_2026-11-29T16:31Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

### Install size

| | MB |
|---|---:|
| kaiten (one static binary) | 9.1 |
| docker (docker dockerd containerd containerd-shim-runc-v2 runc docker-proxy docker-init ctr docker-buildx ) | 264.7 |

### Idle memory (no containers running)

| | RSS MB |
|---|---:|
| kaiten | 0 (no daemon) |
| docker (dockerd + containerd) | 249.9 |

### One idle container (alpine sleep)

| | runtime RSS MB | runtime PSS MB | container process RSS MB |
|---|---:|---:|---:|
| kaiten (shim, includes the FUSE image server) | 28.2 | 26.6 | 0.9 |
| docker (containerd-shim; daemons grew 0.6 MB) | 20.8 | n/a (root) | 0.9 |

### 10 concurrent containers (alpine sleep)

| | start all (ms) | runtime RSS MB total | per container MB | stop+remove all (ms) |
|---|---:|---:|---:|---:|
| kaiten (PSS of shims) | 823 | 152.3 | 15.2 | 533 |
| docker (RSS of shims + daemon growth, plus 256.3 MB of daemons) | 2223 | 203.3 | 20.3 | 184 |

### pull

_2026-11-29T16:35Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

### Cold pull (network-bound; one run each)

| image | kaiten s | docker s | kaiten disk after (MB, cumulative) |
|---|---:|---:|---:|
| alpine | 119.4 | 6.3 | 3.8 |
| nginx:alpine | 25.2 | 25.3 | 28.7 |
| python:3-alpine | 17.2 | 6.2 | 43.0 |
| redis:alpine | 41.8 | 46.6 | 80.6 |
| postgres:16-alpine | 109.7 | 103.8 | 191.8 |
| node:22-alpine | 92.5 | 375.5 | 248.6 |
| **total** | 405.8 | 563.6 | |

### Disk usage for all 6 images

| | MB |
|---|---:|
| uncompressed image size (sum) | 689.3 |
| kaiten on disk (apparent bytes) | 248.6 |
| kaiten on disk (allocated blocks) | 283.4 |
| kaiten chunk objects | 247.8 |
| kaiten layer + image metadata | 0.8 |
| docker, added by these pulls (`docker system df`, shared layers counted once) | 657.2 |

Chunk objects: 14115, layers: 31

### Removing every image and reclaiming space

● freed 260.7 MB · 30 layers, 14115 chunks no longer shared by anything

kaiten rmi + GC of all images: 395 ms; left on disk: 0.0 MB

### lifecycle

_2026-11-29T16:09Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

### Latency (ms, mean ± stddev of 10 runs, --network none)

| operation | kaiten | docker |
|---|---:|---:|
| `run --rm --network none alpine true` | 86.4 ± 17.8 | 265.4 ± 20.6 |
| `run --rm --network none --init alpine echo hi` | 78.0 ± 10.7 | 263.6 ± 16.0 |
| `run --rm --network none python:3-alpine python -c pass` | 212.3 ± 14.8 | 325.6 ± 33.0 |
| `run --rm --network none node:22-alpine node -e 0` | 732.8 ± 78.1 | 333.4 ± 43.0 |
| `create` (median) | 7.5 | 90.5 |
| `start -a` of `true` (median) | 83.5 | 248 |
| `rm` (median) | 8 | 76.5 |
| `exec lcx true` | 9.5 ± 2.9 | 149.7 ± 20.9 |
| `ps -a` | 5.8 ± 1.6 | 67.4 ± 1.7 |
| `inspect lcx` | 10.4 ± 1.3 | 91.5 ± 22.3 |
| `logs lcx` | 5.8 ± 1.4 | 91.3 ± 23.6 |
| `images` | 31.8 ± 1.6 | 94.8 ± 28.3 |
| `stop` (--init, median of 5) | 60 | 124 |
| `pause` + `unpause` (median of 5) | 13 | 176 |

### io

_2026-11-29T16:11Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

### Inside a container (ms, mean ± stddev of 5)

| operation | kaiten | docker |
|---|---:|---:|
| exec baseline (true) | 7.7 ± 0.4 | 163.9 ± 48.2 |
| read 124 MB binary, first time | 330.9 ± 5.2 | 160.1 ± 24.5 |
| read 124 MB binary, again | 15.5 ± 0.4 | 149.6 ± 6.6 |
| node -e 0, first in container | 560.1 ± 64.7 | 181.2 ± 6.3 |
| python imports (json asyncio http email sqlite3), first | 1853.1 ± 170.8 | 1565.0 ± 139.9 |
| python imports, again | 224.1 ± 4.9 | 388.2 ± 68.1 |
| find / (metadata walk), first | 110.3 ± 6.3 | 221.8 ± 44.4 |
| find / (metadata walk), again | 93.6 ± 28.3 | 170.6 ± 15.5 |
| ls -lR /usr (stat every file) | 58.4 ± 2.3 | 187.9 ± 44.0 |
| write 256 MB + fsync (overlay upper) | 237.5 ± 36.9 | 400.0 ± 52.1 |
| create + delete 2000 small files | 160.3 ± 29.2 | 275.2 ± 8.0 |
| copy-up: append 1 byte to 124 MB file | 354.4 ± 36.6 | 256.3 ± 30.1 |

### build

_2026-11-29T16:13Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

### Build time (ms, one run each, network-bound steps included)

| scenario | kaiten.yml | kaiten build (Dockerfile) | docker build (Dockerfile) |
|---|---:|---:|---:|
| cold (no build cache, empty pip cache) | 7170 | 6520 | 6779 |
| rebuild, nothing changed | 64 | 61 | 374 |
| rebuild, app.py changed | 70 | 59 | 545 |
| rebuild, one of 200 sources changed | 85 | 61 | 481 |
| rebuild, dependency added (pip reruns) | 7002 | 6460 | 6142 |

kaiten.yml keeps pip's download cache in a cache volume across builds; the
Dockerfile variant installs with --no-cache-dir and so does docker.

### Storage after the builds

| | MB |
|---|---:|
| kaiten store (all images + build cache, allocated) | 109.7 |
| docker images (`docker system df`) | 246.9 |
| docker build cache (`docker system df`) | 8.394MB |

### dedup

_2026-11-29T16:13Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

### Changing a 200 MB file (MB added on disk)

| change | kaiten | docker |
|---|---:|---:|
| v1: create the file | 205.5 | 200.0 |
| v2: append one line | 0.1 | 200.0 |
| v3: overwrite 16 bytes in the middle | 0.3 | 200.0 |

### Startup does not depend on image size (lazy loading)

| `run --rm IMAGE true` (ms) | kaiten | docker |
|---|---:|---:|
| alpine | 75.1 ± 8.4 | 252.7 ± 7.9 |
| dd:v2 | 86.0 ± 8.9 | 264.8 ± 17.7 |

### transfer

_2026-11-29T16:14Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

### python:3-alpine (ms, one run each; sizes in MB)

| operation | kaiten | docker |
|---|---:|---:|
| commit (50 MB of changes) | 436 | 298 |
| save | 497 | 1430 |
| archive size (MB) | 53.5 | 53.5 |
| load (image already present) | 121 | 289 |
| docker load of the kaiten archive works |  | yes |
| push to local registry | 1764 | 3829 |
| push again (layers exist) | 21 | 84 |
| pull back from local registry (chunks already stored) | 28 | n/a |

### compose

_2026-11-29T16:14Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

### 5 python services in a chain of `after`/`depends_on` (ms, median of 3)

kaiten network: pod; docker: default bridge network.

| operation | kaiten | docker compose |
|---|---:|---:|
| up -d (create + start all) | 281 | 1419 |
| up -d again (nothing changed) | 17 | 161 |
| memory of the running stack, settled (RSS) | 158.0 MB runtime + 156.6 MB containers (PSS: 102.0 + 116.6) | 86.2 MB runtime + 110.1 MB containers, plus 352.9 MB of daemons |
| down | 130 | 1715 |

### vfs

_2026-11-29T16:15Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

dataset: 301M	/home/gautham/.cache/kaiten-bench-tmp/kaiten-ds.vprQ

```
Benchmark 1: /home/gautham/kaiten/kaiten vfs --repo kaiten-data import /home/gautham/.cache/kaiten-bench-tmp/kaiten-ds.vprQ
  Time (mean ± σ):     10.503 s ±  0.664 s    [User: 3.304 s, System: 2.126 s]
VFS objects: 4154, repository: 312M
Benchmark 1: /home/gautham/kaiten/kaiten import /home/gautham/.cache/kaiten-bench-tmp/kaiten-ds.vprQ bench-data
  Time (mean ± σ):      1.404 s ±  0.033 s    [User: 1.336 s, System: 0.077 s]
Image store: 310M
VFS objects after one import: 4154, after two: 4154 (added 0)
Image chunks after one import: 4154, after two: 4154 (added 0)
Benchmark 1: /home/gautham/kaiten/kaiten run --rm --network none alpine true
  Time (mean ± σ):      78.8 ms ±   9.3 ms    [User: 32.7 ms, System: 40.4 ms]
Benchmark 2: /home/gautham/kaiten/kaiten run --rm --network none lazy-big true
  Time (mean ± σ):      86.4 ms ±   8.3 ms    [User: 39.7 ms, System: 39.5 ms]
```

### micro

_2026-11-29T16:18Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

```
pkg: github.com/Gthamsrim1/kaiten/internal/chunk
BenchmarkSplit64KB-16              	    1708	    798781 ns/op	  82.05 MB/s	   89664 B/op	     109 allocs/op
BenchmarkSplit1MB-16               	     120	  12562845 ns/op	  83.47 MB/s	 1382562 B/op	    1621 allocs/op
BenchmarkSplit10MB-16              	       7	 215943829 ns/op	  48.56 MB/s	16671424 B/op	   16093 allocs/op
BenchmarkSplit100MB-16             	       2	1038698534 ns/op	 100.95 MB/s	172747072 B/op	  160327 allocs/op
BenchmarkSplit1MBRandom-16         	     100	  10590064 ns/op	  99.02 MB/s	 1383841 B/op	    1609 allocs/op
BenchmarkSplit1MBRepeated-16       	     100	  11154776 ns/op	  94.00 MB/s	 1222848 B/op	    1036 allocs/op
BenchmarkSplit1MBZeroes-16         	     100	  10586418 ns/op	  99.05 MB/s	 2050245 B/op	    4112 allocs/op
BenchmarkSplit1MBAlternating-16    	     100	  10403118 ns/op	 100.79 MB/s	 1222850 B/op	    1036 allocs/op
BenchmarkSplit1MBSequential-16     	     100	  12044544 ns/op	  87.06 MB/s	 1222850 B/op	    1036 allocs/op
BenchmarkStream16MB-16             	      14	  78313447 ns/op	 214.23 MB/s	 1498249 B/op	       2 allocs/op
BenchmarkBuzhashRoll-16            	258628534	         4.502 ns/op	 222.13 MB/s	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/chunk	19.656s
pkg: github.com/Gthamsrim1/kaiten/internal/cas
BenchmarkPutCompressible-16    	   13092	     87957 ns/op	 745.09 MB/s	     667 B/op	       5 allocs/op
BenchmarkPutRandom-16          	    4237	    244390 ns/op	 268.16 MB/s	  150017 B/op	      31 allocs/op
BenchmarkPutDuplicate-16       	   15340	     84339 ns/op	 777.05 MB/s	     624 B/op	       5 allocs/op
BenchmarkReadAtCached-16       	  274486	      4867 ns/op	13465.61 MB/s	      16 B/op	       0 allocs/op
BenchmarkReadAtFromDisk-16     	   13804	     98470 ns/op	 665.54 MB/s	     856 B/op	      11 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/cas	11.080s
pkg: github.com/Gthamsrim1/kaiten/internal/layer
BenchmarkFromTar-16          	       9	 113357059 ns/op	 182.94 MB/s	21292041 B/op	   28537 allocs/op
BenchmarkMerge5x5000-16      	     141	   8384187 ns/op	 3130066 B/op	   54174 allocs/op
BenchmarkSaveLoad20000-16    	     106	  11335179 ns/op	 6376505 B/op	   20895 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/layer	8.663s
pkg: github.com/Gthamsrim1/kaiten/internal/content
BenchmarkMemoryRead-16             	10817017	       104.2 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWrite-16            	 7572552	       209.0 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWriteAppend-16      	 3896710	       363.0 ns/op	     385 B/op	       0 allocs/op
BenchmarkMemorySize-16             	39245829	        29.41 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryReadParallel-16     	 4821272	       250.2 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWriteParallel-16    	 7219326	       167.3 ns/op	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/content	10.534s
pkg: github.com/Gthamsrim1/kaiten/internal/tree
BenchmarkCreateFile-16            	  885657	      2244 ns/op	     635 B/op	       5 allocs/op
BenchmarkCreateDirectory-16       	  812122	      1669 ns/op	     591 B/op	       4 allocs/op
BenchmarkDeleteFile-16            	 3642243	       444.6 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_10-16             	 7353284	       159.0 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_1000-16           	 7904281	       152.1 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_10000-16          	 7442948	       201.2 ns/op	       0 B/op	       0 allocs/op
BenchmarkReaddir_10-16            	 1873090	       681.5 ns/op	     448 B/op	       2 allocs/op
BenchmarkReaddir_1000-16          	   25297	     47602 ns/op	   40992 B/op	       2 allocs/op
BenchmarkReaddir_10000-16         	    1838	    636791 ns/op	  401440 B/op	       2 allocs/op
BenchmarkCreateFileParallel-16    	  637615	      2172 ns/op	     659 B/op	       5 allocs/op
BenchmarkRename-16                	 1434661	      1062 ns/op	      73 B/op	       4 allocs/op
BenchmarkRenameMove-16            	 2560257	       455.4 ns/op	      32 B/op	       2 allocs/op
BenchmarkFileRead-16              	 5190103	       259.4 ns/op	      24 B/op	       1 allocs/op
BenchmarkFileWrite-16             	 2927888	       360.8 ns/op	      64 B/op	       2 allocs/op
BenchmarkFileGetattr-16           	29427714	        35.90 ns/op	       0 B/op	       0 allocs/op
BenchmarkFileAppendPattern-16     	 4190511	       312.0 ns/op	     139 B/op	       2 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/tree	42.083s
pkg: github.com/Gthamsrim1/kaiten/internal/node
BenchmarkGetNode-16    	1000000000	         0.2870 ns/op	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/node	0.329s
```

