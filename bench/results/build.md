# build

_2026-12-06T15:54Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.7.0_

## Build time (ms, mean ± stddev of 5, network-bound steps included)

| scenario | kaiten.yml | kaiten build (Dockerfile) | docker build (Dockerfile) | docker-rootless build (Dockerfile) | podman build (Dockerfile) |
|---|---:|---:|---:|---:|---:|
| cold (no build cache, empty pip cache) | 7544.0 ± 279.7 | 7088.6 ± 484.0 | 7163.6 ± 731.5 | 7982.2 ± 1691.2 | 11008.2 ± 858.0 |
| rebuild, nothing changed | 86.2 ± 9.1 | 77.4 ± 6.3 | 492.2 ± 53.7 | 452.0 ± 47.9 | 2405.0 ± 441.6 |
| rebuild, app.py changed | 87.8 ± 4.0 | 89.2 ± 16.8 | 499.8 ± 40.8 | 470.4 ± 30.1 | 2340.8 ± 125.3 |
| rebuild, one of 200 sources changed | 136.6 ± 85.3 | 87.4 ± 9.2 | 634.0 ± 63.9 | 673.2 ± 119.1 | 2537.8 ± 73.8 |
| rebuild, dependency added (pip reruns) | 6782.0 ± 681.8 | 7606.6 ± 636.2 | 6931.6 ± 377.4 | 7687.6 ± 1254.0 | 10848.4 ± 507.6 |

kaiten.yml keeps pip's download cache in a cache volume across builds; the
Dockerfile variant installs with --no-cache-dir for every engine.

## Storage after the builds

| | MB |
|---|---:|
| kaiten store (all images + build cache, allocated) | 335.8 |
| docker images (`system df`) | 427.8 |
| docker build cache (`system df`) | 8.394MB |
| docker-rootless images (`system df`) | 427.8 |
| docker-rootless build cache (`system df`) | 8.394MB |
| podman images (`system df`) | 451.4 |
