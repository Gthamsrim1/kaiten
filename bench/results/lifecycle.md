# lifecycle

_2026-11-29T16:09Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

## Latency (ms, mean ± stddev of 10 runs, --network none)

| operation | kaiten | docker |
|---|---:|---:|
| `run --rm --network none alpine true` | 86.4 ± 17.8 | 265.4 ± 20.6 |
| `run --rm --network none --init alpine echo hi` | 78.0 ± 10.7 | 263.6 ± 16.0 |
| `run --rm --network none python:3-alpine python -c pass` | 212.3 ± 14.8 | 325.6 ± 33.0 |
| `run --rm --network none node:22-alpine node -e 0` | 732.8 ± 78.1 | 333.4 ± 43.0 |
| `create` (median) | 7.5 | 90.5 |
| `start -a` of `true` (median) | 83.5 | 248 |
| `rm` (median) | 8 | 76.5 |
| `exec lcx true` | 9.5 ± 2.9 | 149.7 ± 20.9 |
| `ps -a` | 5.8 ± 1.6 | 67.4 ± 1.7 |
| `inspect lcx` | 10.4 ± 1.3 | 91.5 ± 22.3 |
| `logs lcx` | 5.8 ± 1.4 | 91.3 ± 23.6 |
| `images` | 31.8 ± 1.6 | 94.8 ± 28.3 |
| `stop` (--init, median of 5) | 60 | 124 |
| `pause` + `unpause` (median of 5) | 13 | 176 |
