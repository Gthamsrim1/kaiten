# lifecycle

_2026-11-29T10:56Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.2.0_

## Latency (ms, mean ± stddev of 10 runs, --network none)

| operation | kaiten | docker |
|---|---:|---:|
| `run --rm --network none alpine true` | 73.3 ± 8.4 | 261.1 ± 9.8 |
| `run --rm --network none --init alpine echo hi` | 82.9 ± 23.4 | 289.7 ± 33.7 |
| `run --rm --network none python:3-alpine python -c pass` | 230.4 ± 51.1 | 364.5 ± 78.2 |
| `run --rm --network none node:22-alpine node -e 0` | 684.4 ± 161.4 | 327.5 ± 41.4 |
| `create` (median) | 8 | 88 |
| `start -a` of `true` (median) | 67.5 | 248.5 |
| `rm` (median) | 8 | 78 |
| `exec lcx true` | 8.4 ± 0.7 | 173.8 ± 46.9 |
| `ps -a` | 4.9 ± 0.3 | 79.8 ± 11.5 |
| `inspect lcx` | 8.9 ± 0.7 | 83.9 ± 21.7 |
| `logs lcx` | 8.5 ± 0.8 | 90.8 ± 23.0 |
| `images` | 8.4 ± 1.0 | 88.0 ± 19.1 |
| `stop` (--init, median of 5) | 59 | 137 |
| `pause` + `unpause` (median of 5) | 14 | 182 |
