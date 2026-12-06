# dedup

_2026-12-06T16:02Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.7.0_

## Changing a 200 MB file (MB added on disk)

| change | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| v1: create the file | 205.4 | 200.1 | 200.1 | 200.0 |
| v2: append one line | 0.3 | 200.0 | 200.0 | 200.0 |
| v3: overwrite 16 bytes in the middle | 0.2 | 200.2 | 200.2 | 199.5 |

## Startup does not depend on image size (lazy loading)

| `run --rm IMAGE true` (ms) | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| alpine | 89.5 ± 15.5 | 313.3 ± 37.4 | 341.4 ± 34.1 | 437.4 ± 61.4 |
| dd:v2 | 98.5 ± 11.4 | 304.7 ± 24.6 | 330.5 ± 21.6 | 420.8 ± 21.8 |
