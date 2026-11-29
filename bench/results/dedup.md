# dedup

_2026-11-29T11:00Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.2.0_

## Changing a 200 MB file (MB added on disk)

| change | kaiten | docker |
|---|---:|---:|
| v1: create the file | 205.2 | 199.7 |
| v2: append one line | 0.2 | 200.3 |
| v3: overwrite 16 bytes in the middle | 0.3 | 200.3 |

## Startup does not depend on image size (lazy loading)

| `run --rm IMAGE true` (ms) | kaiten | docker |
|---|---:|---:|
| alpine | 66.5 ± 8.9 | 297.9 ± 40.9 |
| dd:v2 | 79.6 ± 9.4 | 256.0 ± 3.5 |
