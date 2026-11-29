# footprint

_2026-11-29T18:35Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

## Install size

| | MB |
|---|---:|
| kaiten (one static binary) | 9.1 |
| docker (docker dockerd containerd containerd-shim-runc-v2 runc docker-proxy docker-init ctr docker-buildx ) | 264.7 |

## Idle memory (no containers running)

| | RSS MB |
|---|---:|
| kaiten | 0 (no daemon) |
| docker (dockerd + containerd) | 281.7 |

## One idle container (alpine sleep)

| | runtime RSS MB | runtime PSS MB | container process RSS MB |
|---|---:|---:|---:|
| kaiten (shim, includes the FUSE image server) | 22.4 | 17.5 | 0.9 |
| docker (containerd-shim; daemons grew 0.1 MB) | 17.1 | n/a (root) | 1.0 |

## 10 concurrent containers (alpine sleep)

| | start all (ms) | runtime RSS MB total | per container MB | stop+remove all (ms) |
|---|---:|---:|---:|---:|
| kaiten (PSS of shims) | 816 | 100.7 | 10.1 | 528 |
| docker (RSS of shims + daemon growth, plus 284.2 MB of daemons) | 2240 | 171.6 | 17.2 | 211 |
