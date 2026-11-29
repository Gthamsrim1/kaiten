# pull

_2026-11-29T10:51Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.2.0_

## Cold pull (network-bound; one run each)

| image | kaiten s | docker s | kaiten disk after (MB, cumulative) |
|---|---:|---:|---:|
| alpine | 5.5 | 7.4 | 3.8 |
| nginx:alpine | 14.6 | 19.7 | 28.7 |
| python:3-alpine | 12.3 | 3.4 | 43.0 |
| redis:alpine | 22.5 | 25.5 | 80.6 |
| postgres:16-alpine | 43.8 | 64.4 | 191.8 |
| node:22-alpine | 35.1 | 37.9 | 248.6 |
| **total** | 133.8 | 158.3 | |

## Disk usage for all 6 images

| | MB |
|---|---:|
| uncompressed image size (sum) | 689.2 |
| kaiten on disk (apparent bytes) | 248.6 |
| kaiten on disk (allocated blocks) | 281.4 |
| kaiten chunk objects | 247.8 |
| kaiten layer + image metadata | 0.8 |
| docker (`docker system df`, shared layers counted once) | 742.6 |

Chunk objects: 14115, layers: 31

## Removing every image and reclaiming space

Reclaimed 260.7MB (30 layers, 14115 chunks)

kaiten rmi + GC of all images: 211 ms; left on disk: 0.0 MB
