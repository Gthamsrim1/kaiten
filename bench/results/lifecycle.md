# lifecycle

_2026-12-02T14:27Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.4.0_

## Latency (ms, mean ± stddev of 10 runs, --network none)

| operation | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| `run --rm --network none alpine true` | 86.9 ± 7.5 | 260.3 ± 11.6 | 276.5 ± 12.3 | 370.7 ± 12.4 |
| `run --rm --network none --init alpine echo hi` | 81.6 ± 6.7 | 249.3 ± 12.1 | 274.5 ± 10.3 | 373.8 ± 7.9 |
| `run --rm --network none python:3-alpine python -c pass` | 212.6 ± 18.1 | 321.0 ± 46.2 | 319.0 ± 22.0 | 396.4 ± 8.3 |
| `run --rm --network none node:22-alpine node -e 0` | 254.3 ± 8.4 | 293.8 ± 18.4 | 309.5 ± 10.7 | 406.6 ± 13.0 |
| `create` (median) | 10 | 84 | 84.5 | 101.5 |
| `start -a` of `true` (median) | 84.5 | 235 | 251.5 | 224.5 |
| `rm` (median) | 7 | 70.5 | 70 | 224.5 |
| `exec lcx true` | 14.2 ± 0.6 | 131.1 ± 11.5 | 140.4 ± 7.7 | 213.8 ± 8.2 |
| `ps -a` | 4.8 ± 0.3 | 65.5 ± 2.6 | 64.5 ± 1.3 | 78.5 ± 2.1 |
| `inspect lcx` | 4.7 ± 0.2 | 64.1 ± 3.0 | 63.9 ± 0.7 | 85.8 ± 4.3 |
| `logs lcx` | 5.0 ± 0.4 | 65.6 ± 2.6 | 64.2 ± 1.5 | 116.1 ± 10.6 |
| `images` | 32.0 ± 1.2 | 84.7 ± 14.5 | 118.2 ± 24.8 | 121.7 ± 28.5 |
| `stop` (--init, median of 5) | 59 | 122 | 144 | 237 |
| `pause` + `unpause` (median of 5) | 16 | 174 | 223 | 242 |
