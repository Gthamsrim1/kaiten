# transfer

_2026-11-29T11:00Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.2.0_

## python:3-alpine (ms, one run each; sizes in MB)

| operation | kaiten | docker |
|---|---:|---:|
| commit (50 MB of changes) | 290 | 289 |
| save | 459 | 519 |
| archive size (MB) | 53.5 | 53.5 |
| load (image already present) | 17 | 133 |
| docker load of the kaiten archive works |  | yes |
| push to local registry | 1802 | 3175 |
| push again (layers exist) | 35 | 81 |
| pull back from local registry (chunks already stored) | 20 | n/a |
