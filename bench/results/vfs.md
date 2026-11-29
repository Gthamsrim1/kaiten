# vfs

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
