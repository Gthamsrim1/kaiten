# vfs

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
