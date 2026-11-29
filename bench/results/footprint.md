# footprint

_2026-11-29T16:31Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

## Install size

| | MB |
|---|---:|
| kaiten (one static binary) | 9.1 |
| docker (docker dockerd containerd containerd-shim-runc-v2 runc docker-proxy docker-init ctr docker-buildx ) | 264.7 |

## Idle memory (no containers running)

| | RSS MB |
|---|---:|
| kaiten | 0 (no daemon) |
| docker (dockerd + containerd) | 249.9 |

## One idle container (alpine sleep)

| | runtime RSS MB | runtime PSS MB | container process RSS MB |
|---|---:|---:|---:|
| kaiten (shim, includes the FUSE image server) | 28.2 | 26.6 | 0.9 |
| docker (containerd-shim; daemons grew 0.6 MB) | 20.8 | n/a (root) | 0.9 |

## 10 concurrent containers (alpine sleep)

| | start all (ms) | runtime RSS MB total | per container MB | stop+remove all (ms) |
|---|---:|---:|---:|---:|
| kaiten (PSS of shims) | 823 | 152.3 | 15.2 | 533 |
| docker (RSS of shims + daemon growth, plus 256.3 MB of daemons) | 2223 | 203.3 | 20.3 | 184 |
