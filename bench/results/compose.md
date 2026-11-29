# compose

_2026-11-29T16:14Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

## 5 python services in a chain of `after`/`depends_on` (ms, median of 3)

kaiten network: pod; docker: default bridge network.

| operation | kaiten | docker compose |
|---|---:|---:|
| up -d (create + start all) | 281 | 1419 |
| up -d again (nothing changed) | 17 | 161 |
| memory of the running stack, settled (RSS) | 158.0 MB runtime + 156.6 MB containers (PSS: 102.0 + 116.6) | 86.2 MB runtime + 110.1 MB containers, plus 352.9 MB of daemons |
| down | 130 | 1715 |
