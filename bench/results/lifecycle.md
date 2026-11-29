# lifecycle

_2026-11-29T18:39Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

## Latency (ms, mean ± stddev of 10 runs, --network none)

| operation | kaiten | docker |
|---|---:|---:|
| `run --rm --network none alpine true` | 78.8 ± 4.5 | 269.6 ± 14.5 |
| `run --rm --network none --init alpine echo hi` | 77.1 ± 9.3 | 343.6 ± 87.5 |
| `run --rm --network none python:3-alpine python -c pass` | 291.4 ± 61.8 | 330.5 ± 29.6 |
| `run --rm --network none node:22-alpine node -e 0` | 652.4 ± 34.1 | 321.8 ± 30.5 |
| `create` (median) | 7 | 86 |
| `start -a` of `true` (median) | 70 | 262 |
| `rm` (median) | 7 | 73.5 |
| `exec lcx true` | 8.0 ± 0.5 | 136.4 ± 9.7 |
| `ps -a` | 5.2 ± 0.4 | 68.3 ± 3.2 |
| `inspect lcx` | 4.9 ± 0.3 | 67.9 ± 1.5 |
| `logs lcx` | 5.2 ± 0.3 | 66.6 ± 2.0 |
| `images` | 31.0 ± 1.1 | 67.6 ± 1.1 |
| `stop` (--init, median of 5) | 59 | 156 |
| `pause` + `unpause` (median of 5) | 14 | 174 |
