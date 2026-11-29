# vfs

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
