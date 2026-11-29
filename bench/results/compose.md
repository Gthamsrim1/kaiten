# compose

_2026-11-29T18:43Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

## 5 python services in a chain of `after`/`depends_on` (ms, median of 3)

kaiten network: pod; docker: default bridge network.

| operation | kaiten | docker compose |
|---|---:|---:|
| up -d (create + start all) | 256 | 1258 |
| up -d again (nothing changed) | 15 | 242 |
| memory of the running stack, settled (RSS) | 161.1 MB runtime + 158.0 MB containers (PSS: 101.3 + 118.2) | 85.7 MB runtime + 109.9 MB containers, plus 166.9 MB of daemons |
| down | 126 | 1630 |
