# footprint

_2026-11-29T10:51Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.2.0_

## Install size

| | MB |
|---|---:|
| kaiten (one static binary) | 8.9 |
| docker (docker dockerd containerd containerd-shim-runc-v2 runc docker-proxy docker-init ctr docker-buildx ) | 264.7 |

## Idle memory (no containers running)

| | RSS MB |
|---|---:|
| kaiten | 0 (no daemon) |
| docker (dockerd + containerd) | 117.7 |

## One idle container (alpine sleep)

| | runtime RSS MB | runtime PSS MB | container process RSS MB |
|---|---:|---:|---:|
| kaiten (shim, includes the FUSE image server) | 17.3 | 15.7 | 0.9 |
| docker (containerd-shim; daemons grew 0.4 MB) | 19.0 | n/a (root) | 0.9 |

## 10 concurrent containers (alpine sleep)

| | start all (ms) | runtime RSS MB total | per container MB | stop+remove all (ms) |
|---|---:|---:|---:|---:|
| kaiten (PSS of shims) | 894 | 93.6 | 9.4 | 526 |
| docker (RSS of shims + daemon growth, plus 126.5 MB of daemons) | 3030 | 184.3 | 18.4 | 200 |
