# dedup

_2026-11-29T18:43Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

## Changing a 200 MB file (MB added on disk)

| change | kaiten | docker |
|---|---:|---:|
| v1: create the file | 205.3 | 200.0 |
| v2: append one line | 0.2 | 200.0 |
| v3: overwrite 16 bytes in the middle | 0.2 | 200.0 |

## Startup does not depend on image size (lazy loading)

| `run --rm IMAGE true` (ms) | kaiten | docker |
|---|---:|---:|
| alpine | 88.1 ± 16.4 | 284.9 ± 51.6 |
| dd:v2 | 89.4 ± 5.6 | 265.2 ± 18.4 |
