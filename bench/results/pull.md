# pull

_2026-12-02T13:02Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.4.0_

## Cold pull (network-bound; one run each)

| image | kaiten | docker | docker-rootless | podman | kaiten disk after (MB, cumulative) |
|---|---:|---:|---:|---:|---:|
| alpine | 3.0 | 4.5 | 4.4 | 4.0 | 3.8 |
| nginx:alpine | 5.5 | 15.8 | 10.1 | 7.5 | 28.7 |
| python:3-alpine | 5.0 | 14.8 | 4.6 | 8.3 | 43.0 |
| redis:alpine | 8.0 | 12.4 | 16.7 | 10.3 | 80.6 |
| postgres:16-alpine | 12.5 | 16.7 | 20.9 | 15.0 | 191.8 |
| node:22-alpine | 6.8 | 12.2 | 13.9 | 10.6 | 248.6 |
| **total** | 40.8 | 76.4 | 70.6 | 55.7 |  |

## Disk usage for all 6 images

| | MB |
|---|---:|
| uncompressed image size (sum) | 689.3 |
| kaiten on disk (apparent bytes) | 248.6 |
| kaiten on disk (allocated blocks) | 283.4 |
| kaiten chunk objects | 247.8 |
| kaiten layer + image metadata | 0.8 |
| docker, added by these pulls (`system df`, shared layers counted once) | 606.0 |
| docker-rootless, added by these pulls (`system df`, shared layers counted once) | 606.0 |
| podman, added by these pulls (`system df`, shared layers counted once) | 665.9 |

Chunk objects: 14115, layers: 31

## Removing every image and reclaiming space

● freed 260.7 MB · 30 layers, 14115 chunks no longer shared by anything

kaiten rmi + GC of all images: 364 ms; left on disk: 0.0 MB
