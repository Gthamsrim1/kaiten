# transfer

_2026-11-29T16:14Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

## python:3-alpine (ms, one run each; sizes in MB)

| operation | kaiten | docker |
|---|---:|---:|
| commit (50 MB of changes) | 436 | 298 |
| save | 497 | 1430 |
| archive size (MB) | 53.5 | 53.5 |
| load (image already present) | 121 | 289 |
| docker load of the kaiten archive works |  | yes |
| push to local registry | 1764 | 3829 |
| push again (layers exist) | 21 | 84 |
| pull back from local registry (chunks already stored) | 28 | n/a |
