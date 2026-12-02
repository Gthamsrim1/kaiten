# dedup

_2026-12-02T14:34Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.4.0_

## Changing a 200 MB file (MB added on disk)

| change | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| v1: create the file | 205.4 | 200.0 | 200.0 | 200.0 |
| v2: append one line | 0.4 | 200.0 | 200.0 | 200.0 |
| v3: overwrite 16 bytes in the middle | 0.2 | 199.8 | 200.0 | 200.1 |

## Startup does not depend on image size (lazy loading)

| `run --rm IMAGE true` (ms) | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| alpine | 81.0 ± 5.9 | 250.1 ± 16.6 | 277.5 ± 22.5 | 386.3 ± 20.9 |
| dd:v2 | 92.5 ± 7.1 | 254.9 ± 15.3 | 285.6 ± 17.6 | 374.1 ± 16.3 |
