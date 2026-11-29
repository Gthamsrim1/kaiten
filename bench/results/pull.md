# pull

_2026-11-29T16:35Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

## Cold pull (network-bound; one run each)

| image | kaiten s | docker s | kaiten disk after (MB, cumulative) |
|---|---:|---:|---:|
| alpine | 119.4 | 6.3 | 3.8 |
| nginx:alpine | 25.2 | 25.3 | 28.7 |
| python:3-alpine | 17.2 | 6.2 | 43.0 |
| redis:alpine | 41.8 | 46.6 | 80.6 |
| postgres:16-alpine | 109.7 | 103.8 | 191.8 |
| node:22-alpine | 92.5 | 375.5 | 248.6 |
| **total** | 405.8 | 563.6 | |

## Disk usage for all 6 images

| | MB |
|---|---:|
| uncompressed image size (sum) | 689.3 |
| kaiten on disk (apparent bytes) | 248.6 |
| kaiten on disk (allocated blocks) | 283.4 |
| kaiten chunk objects | 247.8 |
| kaiten layer + image metadata | 0.8 |
| docker, added by these pulls (`docker system df`, shared layers counted once) | 657.2 |

Chunk objects: 14115, layers: 31

## Removing every image and reclaiming space

● freed 260.7 MB · 30 layers, 14115 chunks no longer shared by anything

kaiten rmi + GC of all images: 395 ms; left on disk: 0.0 MB
