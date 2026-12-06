# transfer

_2026-12-06T16:04Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.7.0_

## python:3-alpine (ms, median of 5; sizes in MB)

| operation | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| commit (50 MB of changes) | 431 | 661 | 676 | 941 |
| save | 571 | 656 | 687 | 553 |
| archive size (MB) | 53.5 | 53.5 | 53.5 | 53.5 |
| load (image already present) | 24 | 187 | 191 | 202 |
| loads the kaiten archive |  | yes | yes | yes |
| push to an empty local registry | 1603 | 4146 | FAILED | 729 |
| push again (layers exist) | 23 | 111 | FAILED | 189 |
| push as zstd:chunked to an empty registry | 1580 |  |  | 6390 |
| pull back from local registry (chunks already stored) | 34 |  |  |  |

docker-rootless runs its daemon in its own network namespace, where
localhost:5000 is not the host's registry, so its push rows can show FAILED.
