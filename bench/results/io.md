# io

_2026-12-02T14:55Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.4.0_

## Inside a container (ms, mean ± stddev of 5)

| operation | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| exec baseline (true) | 15.2 ± 0.8 | 139.1 ± 20.3 | 144.9 ± 4.8 | 228.2 ± 17.3 |
| read 124 MB binary, first time | 271.1 ± 18.4 | 144.0 ± 12.5 | 141.7 ± 7.7 | 203.9 ± 8.8 |
| read 124 MB binary, again | 22.9 ± 1.6 | 142.0 ± 9.2 | 143.5 ± 7.5 | 216.1 ± 18.5 |
| node -e 0, first in container | 187.6 ± 12.3 | 182.9 ± 6.8 | 173.8 ± 11.8 | 251.1 ± 19.0 |
| python imports (json asyncio http email sqlite3), first | 1643.5 ± 43.7 | 1341.0 ± 37.3 | 1389.6 ± 71.0 | 1412.7 ± 55.1 |
| python imports, again | 244.9 ± 12.6 | 317.1 ± 27.9 | 315.2 ± 10.5 | 380.3 ± 14.4 |
| find / (metadata walk), first | 145.0 ± 8.4 | 169.3 ± 9.1 | 166.7 ± 3.8 | 215.7 ± 24.6 |
| find / (metadata walk), again | 85.3 ± 10.8 | 163.9 ± 14.8 | 158.8 ± 8.5 | 239.7 ± 27.8 |
| ls -lR /usr (stat every file) | 98.7 ± 16.2 | 158.4 ± 13.1 | 160.7 ± 12.1 | 235.3 ± 20.4 |
| write 256 MB + fsync (overlay upper) | 254.6 ± 11.8 | 344.7 ± 16.0 | 336.9 ± 15.7 | 707.5 ± 11.9 |
| create + delete 2000 small files | 165.6 ± 8.4 | 260.4 ± 12.6 | 268.1 ± 6.4 | 363.8 ± 23.4 |
| copy-up: append 1 byte to 124 MB file | 248.3 ± 31.3 | 227.4 ± 8.9 | 252.0 ± 48.7 | 321.4 ± 49.3 |
