# vfs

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
