# vfs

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
