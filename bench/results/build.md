# build

_2026-11-29T12:31Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.2.0_

## Build time (ms, one run each, network-bound steps included)

| scenario | kaiten.yml | kaiten build (Dockerfile) | docker build (Dockerfile) |
|---|---:|---:|---:|
| cold (no build cache, empty pip cache) | 5855 | 7074 | 6567 |
| rebuild, nothing changed | 54 | 55 | 394 |
| rebuild, app.py changed | 59 | 57 | 421 |
| rebuild, one of 200 sources changed | 59 | 61 | 508 |
| rebuild, dependency added (pip reruns) | 5656 | 6043 | 5726 |

kaiten.yml keeps pip's download cache in a cache volume across builds; the
Dockerfile variant installs with --no-cache-dir and so does docker.

## Storage after the builds

| | MB |
|---|---:|
| kaiten store (all images + build cache, allocated) | 52.9 |
| docker images (`docker system df`) | 819.1 |
| docker build cache (`docker system df`) | 662.7MB |
