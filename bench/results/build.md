# build

_2026-11-29T18:42Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

## Build time (ms, one run each, network-bound steps included)

| scenario | kaiten.yml | kaiten build (Dockerfile) | docker build (Dockerfile) |
|---|---:|---:|---:|
| cold (no build cache, empty pip cache) | 7379 | 6077 | 6811 |
| rebuild, nothing changed | 82 | 83 | 394 |
| rebuild, app.py changed | 61 | 65 | 425 |
| rebuild, one of 200 sources changed | 61 | 71 | 495 |
| rebuild, dependency added (pip reruns) | 5759 | 5910 | 5368 |

kaiten.yml keeps pip's download cache in a cache volume across builds; the
Dockerfile variant installs with --no-cache-dir and so does docker.

## Storage after the builds

| | MB |
|---|---:|
| kaiten store (all images + build cache, allocated) | 109.8 |
| docker images (`docker system df`) | 246.9 |
| docker build cache (`docker system df`) | 8.394MB |
