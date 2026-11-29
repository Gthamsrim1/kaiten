# transfer

_2026-11-29T18:43Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

## python:3-alpine (ms, one run each; sizes in MB)

| operation | kaiten | docker |
|---|---:|---:|
| commit (50 MB of changes) | 324 | 759 |
| save | 458 | 775 |
| archive size (MB) | 53.5 | 53.5 |
| load (image already present) | 41 | 124 |
| docker load of the kaiten archive works |  | yes |
| push to local registry | 1585 | 3100 |
| push again (layers exist) | 22 | 87 |
| pull back from local registry (chunks already stored) | 26 | n/a |
