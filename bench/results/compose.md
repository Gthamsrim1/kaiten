# compose

_2026-11-29T11:01Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.2.0_

## 5 python services in a chain of `after`/`depends_on` (ms, median of 3)

kaiten network: host (pasta not installed); docker: default bridge network.

| operation | kaiten | docker compose |
|---|---:|---:|
| up -d (create + start all) | 444 | 1435 |
| up -d again (nothing changed) | 11 | 137 |
| memory of the running stack, settled (RSS) | 148.7 MB runtime + 160.9 MB containers (PSS: 107.0 + 122.4) | 89.8 MB runtime + 109.8 MB containers, plus 131.8 MB of daemons |
| down | 274 | 1583 |
