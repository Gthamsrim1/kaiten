# kaiten benchmark results

### footprint

_2026-11-29T18:35Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

### Install size

| | MB |
|---|---:|
| kaiten (one static binary) | 9.1 |
| docker (docker dockerd containerd containerd-shim-runc-v2 runc docker-proxy docker-init ctr docker-buildx ) | 264.7 |

### Idle memory (no containers running)

| | RSS MB |
|---|---:|
| kaiten | 0 (no daemon) |
| docker (dockerd + containerd) | 281.7 |

### One idle container (alpine sleep)

| | runtime RSS MB | runtime PSS MB | container process RSS MB |
|---|---:|---:|---:|
| kaiten (shim, includes the FUSE image server) | 22.4 | 17.5 | 0.9 |
| docker (containerd-shim; daemons grew 0.1 MB) | 17.1 | n/a (root) | 1.0 |

### 10 concurrent containers (alpine sleep)

| | start all (ms) | runtime RSS MB total | per container MB | stop+remove all (ms) |
|---|---:|---:|---:|---:|
| kaiten (PSS of shims) | 816 | 100.7 | 10.1 | 528 |
| docker (RSS of shims + daemon growth, plus 284.2 MB of daemons) | 2240 | 171.6 | 17.2 | 211 |

### pull

_2026-11-29T18:36Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

### Cold pull (network-bound; one run each)

| image | kaiten s | docker s | kaiten disk after (MB, cumulative) |
|---|---:|---:|---:|
| alpine | 3.8 | 6.3 | 3.8 |
| nginx:alpine | 8.9 | 12.8 | 28.7 |
| python:3-alpine | 6.4 | 9.6 | 43.0 |
| redis:alpine | 13.4 | 17.5 | 80.6 |
| postgres:16-alpine | 27.0 | 34.1 | 191.8 |
| node:22-alpine | 13.2 | 20.6 | 248.6 |
| **total** | 72.8 | 100.9 | |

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

kaiten rmi + GC of all images: 326 ms; left on disk: 0.0 MB

### lifecycle

_2026-11-29T18:39Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

### Latency (ms, mean ± stddev of 10 runs, --network none)

| operation | kaiten | docker |
|---|---:|---:|
| `run --rm --network none alpine true` | 78.8 ± 4.5 | 269.6 ± 14.5 |
| `run --rm --network none --init alpine echo hi` | 77.1 ± 9.3 | 343.6 ± 87.5 |
| `run --rm --network none python:3-alpine python -c pass` | 291.4 ± 61.8 | 330.5 ± 29.6 |
| `run --rm --network none node:22-alpine node -e 0` | 652.4 ± 34.1 | 321.8 ± 30.5 |
| `create` (median) | 7 | 86 |
| `start -a` of `true` (median) | 70 | 262 |
| `rm` (median) | 7 | 73.5 |
| `exec lcx true` | 8.0 ± 0.5 | 136.4 ± 9.7 |
| `ps -a` | 5.2 ± 0.4 | 68.3 ± 3.2 |
| `inspect lcx` | 4.9 ± 0.3 | 67.9 ± 1.5 |
| `logs lcx` | 5.2 ± 0.3 | 66.6 ± 2.0 |
| `images` | 31.0 ± 1.1 | 67.6 ± 1.1 |
| `stop` (--init, median of 5) | 59 | 156 |
| `pause` + `unpause` (median of 5) | 14 | 174 |

### io

_2026-11-29T18:40Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

### Inside a container (ms, mean ± stddev of 5)

| operation | kaiten | docker |
|---|---:|---:|
| exec baseline (true) | 8.2 ± 0.6 | 143.4 ± 7.5 |
| read 124 MB binary, first time | 307.3 ± 19.7 | 143.8 ± 6.0 |
| read 124 MB binary, again | 16.5 ± 1.8 | 153.9 ± 5.9 |
| node -e 0, first in container | 565.8 ± 36.5 | 198.9 ± 18.8 |
| python imports (json asyncio http email sqlite3), first | 1701.5 ± 104.8 | 1354.4 ± 43.6 |
| python imports, again | 225.3 ± 19.2 | 324.4 ± 6.2 |
| find / (metadata walk), first | 107.2 ± 6.6 | 205.5 ± 51.0 |
| find / (metadata walk), again | 67.0 ± 5.0 | 187.9 ± 41.0 |
| ls -lR /usr (stat every file) | 58.4 ± 3.3 | 160.2 ± 9.2 |
| write 256 MB + fsync (overlay upper) | 247.9 ± 40.0 | 347.9 ± 7.6 |
| create + delete 2000 small files | 159.7 ± 47.2 | 276.8 ± 16.3 |
| copy-up: append 1 byte to 124 MB file | 336.4 ± 26.3 | 240.8 ± 18.2 |

### build

_2026-11-29T18:42Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

### Build time (ms, one run each, network-bound steps included)

| scenario | kaiten.yml | kaiten build (Dockerfile) | docker build (Dockerfile) |
|---|---:|---:|---:|
| cold (no build cache, empty pip cache) | 7379 | 6077 | 6811 |
| rebuild, nothing changed | 82 | 83 | 394 |
| rebuild, app.py changed | 61 | 65 | 425 |
| rebuild, one of 200 sources changed | 61 | 71 | 495 |
| rebuild, dependency added (pip reruns) | 5759 | 5910 | 5368 |

kaiten.yml keeps pip's download cache in a cache volume across builds; the
Dockerfile variant installs with --no-cache-dir and so does docker.

### Storage after the builds

| | MB |
|---|---:|
| kaiten store (all images + build cache, allocated) | 109.8 |
| docker images (`docker system df`) | 246.9 |
| docker build cache (`docker system df`) | 8.394MB |

### dedup

_2026-11-29T18:43Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

### Changing a 200 MB file (MB added on disk)

| change | kaiten | docker |
|---|---:|---:|
| v1: create the file | 205.3 | 200.0 |
| v2: append one line | 0.2 | 200.0 |
| v3: overwrite 16 bytes in the middle | 0.2 | 200.0 |

### Startup does not depend on image size (lazy loading)

| `run --rm IMAGE true` (ms) | kaiten | docker |
|---|---:|---:|
| alpine | 88.1 ± 16.4 | 284.9 ± 51.6 |
| dd:v2 | 89.4 ± 5.6 | 265.2 ± 18.4 |

### transfer

_2026-11-29T18:43Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

### python:3-alpine (ms, one run each; sizes in MB)

| operation | kaiten | docker |
|---|---:|---:|
| commit (50 MB of changes) | 324 | 759 |
| save | 458 | 775 |
| archive size (MB) | 53.5 | 53.5 |
| load (image already present) | 41 | 124 |
| docker load of the kaiten archive works |  | yes |
| push to local registry | 1585 | 3100 |
| push again (layers exist) | 22 | 87 |
| pull back from local registry (chunks already stored) | 26 | n/a |

### compose

_2026-11-29T18:43Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

### 5 python services in a chain of `after`/`depends_on` (ms, median of 3)

kaiten network: pod; docker: default bridge network.

| operation | kaiten | docker compose |
|---|---:|---:|
| up -d (create + start all) | 256 | 1258 |
| up -d again (nothing changed) | 15 | 242 |
| memory of the running stack, settled (RSS) | 161.1 MB runtime + 158.0 MB containers (PSS: 101.3 + 118.2) | 85.7 MB runtime + 109.9 MB containers, plus 166.9 MB of daemons |
| down | 126 | 1630 |

### vfs

_2026-11-29T18:44Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

dataset: 301M	/home/gautham/.cache/kaiten-bench-tmp/kaiten-ds.ZVHV

```
Benchmark 1: /home/gautham/kaiten/kaiten vfs --repo kaiten-data import /home/gautham/.cache/kaiten-bench-tmp/kaiten-ds.ZVHV
  Time (mean ± σ):     10.224 s ±  0.791 s    [User: 3.089 s, System: 2.079 s]
VFS objects: 4088, repository: 311M
Benchmark 1: /home/gautham/kaiten/kaiten import /home/gautham/.cache/kaiten-bench-tmp/kaiten-ds.ZVHV bench-data
  Time (mean ± σ):      1.430 s ±  0.062 s    [User: 1.354 s, System: 0.074 s]
Image store: 310M
VFS objects after one import: 4088, after two: 4088 (added 0)
Image chunks after one import: 4088, after two: 4088 (added 0)
Benchmark 1: /home/gautham/kaiten/kaiten run --rm --network none alpine true
  Time (mean ± σ):      78.3 ms ±  10.8 ms    [User: 27.5 ms, System: 42.1 ms]
Benchmark 2: /home/gautham/kaiten/kaiten run --rm --network none lazy-big true
  Time (mean ± σ):      84.0 ms ±  11.0 ms    [User: 35.7 ms, System: 40.0 ms]
```

### micro

_2026-11-29T18:47Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

```
pkg: github.com/Gthamsrim1/kaiten/internal/chunk
BenchmarkSplit64KB-16              	    1652	    757152 ns/op	  86.56 MB/s	   89091 B/op	     106 allocs/op
BenchmarkSplit1MB-16               	     128	   9467921 ns/op	 110.75 MB/s	 1383920 B/op	    1624 allocs/op
BenchmarkSplit10MB-16              	      13	  92235556 ns/op	 113.68 MB/s	16669472 B/op	   16032 allocs/op
BenchmarkSplit100MB-16             	       2	 889017307 ns/op	 117.95 MB/s	172743684 B/op	  160260 allocs/op
BenchmarkSplit1MBRandom-16         	     126	   9685037 ns/op	 108.27 MB/s	 1381186 B/op	    1621 allocs/op
BenchmarkSplit1MBRepeated-16       	     133	   8835570 ns/op	 118.68 MB/s	 1222849 B/op	    1036 allocs/op
BenchmarkSplit1MBZeroes-16         	     122	   9706770 ns/op	 108.03 MB/s	 2050240 B/op	    4112 allocs/op
BenchmarkSplit1MBAlternating-16    	     129	   9245357 ns/op	 113.42 MB/s	 1222848 B/op	    1036 allocs/op
BenchmarkSplit1MBSequential-16     	     134	   9004618 ns/op	 116.45 MB/s	 1222850 B/op	    1036 allocs/op
BenchmarkStream16MB-16             	      15	  70931103 ns/op	 236.53 MB/s	 1398369 B/op	       2 allocs/op
BenchmarkBuzhashRoll-16            	262529247	         4.392 ns/op	 227.67 MB/s	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/chunk	22.366s
pkg: github.com/Gthamsrim1/kaiten/internal/cas
BenchmarkPutCompressible-16    	   15579	     75763 ns/op	 865.01 MB/s	     660 B/op	       5 allocs/op
BenchmarkPutRandom-16          	    5245	    212818 ns/op	 307.94 MB/s	  150012 B/op	      31 allocs/op
BenchmarkPutDuplicate-16       	   16110	     72204 ns/op	 907.65 MB/s	     624 B/op	       5 allocs/op
BenchmarkReadAtCached-16       	  268356	      3775 ns/op	17358.52 MB/s	      17 B/op	       0 allocs/op
BenchmarkReadAtFromDisk-16     	   16165	     76468 ns/op	 857.04 MB/s	     879 B/op	      11 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/cas	10.278s
pkg: github.com/Gthamsrim1/kaiten/internal/layer
BenchmarkFromTar-16          	      10	 108469390 ns/op	 191.18 MB/s	21030632 B/op	   28500 allocs/op
BenchmarkMerge5x5000-16      	     150	   7963057 ns/op	 3128567 B/op	   54142 allocs/op
BenchmarkSaveLoad20000-16    	     123	   9983954 ns/op	 6372940 B/op	   20821 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/layer	5.886s
pkg: github.com/Gthamsrim1/kaiten/internal/content
BenchmarkMemoryRead-16             	11875384	        96.26 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWrite-16            	 7209854	       158.4 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWriteAppend-16      	 4399672	       305.4 ns/op	     341 B/op	       0 allocs/op
BenchmarkMemorySize-16             	42553155	        28.52 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryReadParallel-16     	 5760106	       208.6 ns/op	       0 B/op	       0 allocs/op
BenchmarkMemoryWriteParallel-16    	 6961000	       161.3 ns/op	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/content	8.154s
pkg: github.com/Gthamsrim1/kaiten/internal/tree
BenchmarkCreateFile-16            	  959611	      1649 ns/op	     694 B/op	       5 allocs/op
BenchmarkCreateDirectory-16       	  878060	      1463 ns/op	     593 B/op	       4 allocs/op
BenchmarkDeleteFile-16            	 3195570	       400.7 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_10-16             	 7913338	       159.2 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_1000-16           	 8155870	       136.9 ns/op	       0 B/op	       0 allocs/op
BenchmarkLookup_10000-16          	 8534227	       137.3 ns/op	       0 B/op	       0 allocs/op
BenchmarkReaddir_10-16            	 1892074	       628.6 ns/op	     448 B/op	       2 allocs/op
BenchmarkReaddir_1000-16          	   25161	     46417 ns/op	   40992 B/op	       2 allocs/op
BenchmarkReaddir_10000-16         	    2067	    558384 ns/op	  401440 B/op	       2 allocs/op
BenchmarkCreateFileParallel-16    	  606022	      2127 ns/op	     666 B/op	       5 allocs/op
BenchmarkRename-16                	 1352202	       812.0 ns/op	      48 B/op	       3 allocs/op
BenchmarkRenameMove-16            	 2662567	       429.9 ns/op	      32 B/op	       2 allocs/op
BenchmarkFileRead-16              	 4990612	       242.8 ns/op	      24 B/op	       1 allocs/op
BenchmarkFileWrite-16             	 3801618	       309.5 ns/op	      64 B/op	       2 allocs/op
BenchmarkFileGetattr-16           	33945720	        33.07 ns/op	       0 B/op	       0 allocs/op
BenchmarkFileAppendPattern-16     	 4180198	       313.5 ns/op	     139 B/op	       2 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/tree	35.667s
pkg: github.com/Gthamsrim1/kaiten/internal/node
BenchmarkGetNode-16    	1000000000	         0.5552 ns/op	       0 B/op	       0 allocs/op
ok  	github.com/Gthamsrim1/kaiten/internal/node	0.619s
```

