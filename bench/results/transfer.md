# transfer

_2026-12-02T14:35Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.4.0_

## python:3-alpine (ms, one run each; sizes in MB)

| operation | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| commit (50 MB of changes) | 303 | 787 | 780 | 725 |
| save | 433 | 883 | 921 | 690 |
| archive size (MB) | 53.5 | 53.5 | 53.5 | 53.5 |
| load (image already present) | 79 | 142 | 164 | 159 |
| loads the kaiten archive |  | yes | yes | yes |
| push to local registry | 1761 | 3194 | FAILED | 658 |
| push again (layers exist) | 20 | 84 | FAILED | 243 |
| pull back from local registry (chunks already stored) | 121 |  |  |  |

docker-rootless runs its daemon in its own network namespace, where
localhost:5000 is not the host's registry, so its push rows can show FAILED.
