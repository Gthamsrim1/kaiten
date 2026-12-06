# lifecycle

_2026-12-06T15:46Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.7.0_

## Latency (ms, mean ± stddev of 10 runs, --network none)

| operation | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| `run --rm --network none alpine true` | 96.4 ± 10.8 | 305.7 ± 14.0 | 332.7 ± 34.9 | 433.9 ± 15.8 |
| `run --rm --network none --init alpine echo hi` | 88.7 ± 8.7 | 317.1 ± 17.4 | 312.7 ± 11.3 | 430.3 ± 25.7 |
| `run --rm --network none python:3-alpine python -c pass` | 270.1 ± 13.8 | 368.3 ± 24.4 | 374.4 ± 48.4 | 480.6 ± 17.6 |
| `run --rm --network none node:22-alpine node -e 0` | 345.4 ± 45.5 | 345.5 ± 11.2 | 440.9 ± 81.8 | 497.5 ± 35.5 |
| `create` (median) | 11 | 102.5 | 100 | 130 |
| `start -a` of `true` (median) | 94.5 | 301.5 | 305 | 279.5 |
| `rm` (median) | 10 | 91 | 85 | 245.5 |
| `exec lcx true` | 21.9 ± 2.2 | 169.2 ± 10.3 | 166.6 ± 8.5 | 247.5 ± 15.6 |
| `ps -a` | 5.8 ± 0.6 | 84.9 ± 3.7 | 88.7 ± 9.7 | 107.9 ± 6.3 |
| `inspect lcx` | 7.8 ± 1.6 | 86.6 ± 7.8 | 84.5 ± 12.0 | 99.3 ± 3.2 |
| `logs lcx` | 6.1 ± 0.4 | 76.6 ± 1.8 | 81.3 ± 7.3 | 137.0 ± 9.0 |
| `images` | 7.8 ± 0.9 | 80.4 ± 1.4 | 81.0 ± 1.7 | 118.8 ± 19.3 |
| `stop` (--init, median of 5) | 27 | 132 | 160 | 286 |
| `pause` + `unpause` (median of 5) | 20 | 195 | 225 | 253 |
