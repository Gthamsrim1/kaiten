# compose

_2026-12-06T16:07Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.7.0_

## 5 python services in a chain of `after`/`depends_on` (ms, median of 3)

kaiten network: pod; other engines: their compose tool's default network
(docker compose for docker, podman-compose for podman).

| operation | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| up -d (create + start all) | 413 | 1597 | 1478 | 4495 |
| up -d again (nothing changed) | 14 | 250 | 193 | 1724 |
| memory of the running stack, settled (RSS) | 108.9 MB runtime + 168.6 MB containers | 92.5 MB runtime + 109.9 MB containers, plus 153.5 MB of daemons | 100.9 MB runtime + 112.9 MB containers, plus 158.2 MB of daemons | 10.7 MB runtime + 112.5 MB containers, plus 0.1 MB of daemons |
| down | 171 | 1840 | 1585 | 2257 |
