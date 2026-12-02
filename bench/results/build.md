# build

_2026-12-02T14:33Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.4.0_

## Build time (ms, one run each, network-bound steps included)

| scenario | kaiten.yml | kaiten build (Dockerfile) | docker build (Dockerfile) | docker-rootless build (Dockerfile) | podman build (Dockerfile) |
|---|---:|---:|---:|---:|---:|
| cold (no build cache, empty pip cache) | 5774 | 5654 | 5535 | 4887 | 7455 |
| rebuild, nothing changed | 84 | 70 | 394 | 366 | 1760 |
| rebuild, app.py changed | 73 | 72 | 380 | 365 | 1834 |
| rebuild, one of 200 sources changed | 79 | 68 | 506 | 754 | 2246 |
| rebuild, dependency added (pip reruns) | 5412 | 5830 | 5550 | 5408 | 7959 |

kaiten.yml keeps pip's download cache in a cache volume across builds; the
Dockerfile variant installs with --no-cache-dir for every engine.

## Storage after the builds

| | MB |
|---|---:|
| kaiten store (all images + build cache, allocated) | 122.4 |
| docker images (`system df`) | 358.6 |
| docker build cache (`system df`) | 734MB |
| docker-rootless images (`system df`) | 290.1 |
| docker-rootless build cache (`system df`) | 645.9MB |
| podman images (`system df`) | 302.4 |
