# build

_2026-11-29T16:13Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

## Build time (ms, one run each, network-bound steps included)

| scenario | kaiten.yml | kaiten build (Dockerfile) | docker build (Dockerfile) |
|---|---:|---:|---:|
| cold (no build cache, empty pip cache) | 7170 | 6520 | 6779 |
| rebuild, nothing changed | 64 | 61 | 374 |
| rebuild, app.py changed | 70 | 59 | 545 |
| rebuild, one of 200 sources changed | 85 | 61 | 481 |
| rebuild, dependency added (pip reruns) | 7002 | 6460 | 6142 |

kaiten.yml keeps pip's download cache in a cache volume across builds; the
Dockerfile variant installs with --no-cache-dir and so does docker.

## Storage after the builds

| | MB |
|---|---:|
| kaiten store (all images + build cache, allocated) | 109.7 |
| docker images (`docker system df`) | 246.9 |
| docker build cache (`docker system df`) | 8.394MB |
