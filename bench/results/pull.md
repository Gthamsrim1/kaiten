# pull

_2026-12-06T15:36Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.7.0_

## Cold pull (network-bound; one run each)

| image | kaiten | docker | docker-rootless | podman | kaiten disk after (MB, cumulative) |
|---|---:|---:|---:|---:|---:|
| alpine | 6.0 | 15.5 | 5.6 | 5.1 | 3.9 |
| nginx:alpine | 5.6 | 12.4 | 10.6 | 12.8 | 32.3 |
| python:3-alpine | 9.9 | 18.9 | 9.3 | 3.1 | 46.6 |
| redis:alpine | 8.4 | 22.6 | 13.6 | 10.1 | 84.4 |
| postgres:16-alpine | 16.4 | 25.1 | 26.3 | 25.6 | 195.5 |
| node:22-alpine | 13.0 | 4.5 | 31.2 | 16.5 | 253.3 |
| **total** | 59.4 | 98.9 | 96.6 | 73.3 |  |

## Disk usage for all 6 images

| | MB |
|---|---:|
| uncompressed image size (sum) | 695.1 |
| kaiten on disk (apparent bytes) | 253.3 |
| kaiten on disk (allocated blocks) | 288.6 |
| kaiten chunk objects | 252.4 |
| kaiten layer + image metadata | 0.9 |
| docker, added by these pulls (`system df`, shared layers counted once) | 510.5 |
| docker-rootless, added by these pulls (`system df`, shared layers counted once) | 671.0 |
| podman, added by these pulls (`system df`, shared layers counted once) | 626.6 |

Chunk objects: 14281, layers: 33

## Removing every image and reclaiming space

● freed 265.6 MB · 31 layers, 14281 chunks no longer shared by anything

kaiten rmi + GC of all images: 466 ms; left on disk: 0.0 MB
