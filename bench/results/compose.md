# compose

_2026-12-02T14:36Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.4.0_

## 5 python services in a chain of `after`/`depends_on` (ms, median of 3)

kaiten network: pod; other engines: their compose tool's default network
(docker compose for docker, podman-compose for podman).

| operation | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| up -d (create + start all) | 253 | 1187 | 1221 | 3461 |
| up -d again (nothing changed) | 10 | 142 | 148 | 1305 |
| memory of the running stack, settled (RSS) | 115.7 MB runtime + 160.4 MB containers | 102.4 MB runtime + 110.3 MB containers, plus 174.4 MB of daemons | 105.0 MB runtime + 110.4 MB containers, plus 203.2 MB of daemons | 10.3 MB runtime + 110.1 MB containers, plus 0.7 MB of daemons |
| down | 131 | 1591 | 1471 | 1900 |
