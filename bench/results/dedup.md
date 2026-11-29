# dedup

_2026-11-29T16:13Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

## Changing a 200 MB file (MB added on disk)

| change | kaiten | docker |
|---|---:|---:|
| v1: create the file | 205.5 | 200.0 |
| v2: append one line | 0.1 | 200.0 |
| v3: overwrite 16 bytes in the middle | 0.3 | 200.0 |

## Startup does not depend on image size (lazy loading)

| `run --rm IMAGE true` (ms) | kaiten | docker |
|---|---:|---:|
| alpine | 75.1 ± 8.4 | 252.7 ± 7.9 |
| dd:v2 | 86.0 ± 8.9 | 264.8 ± 17.7 |
