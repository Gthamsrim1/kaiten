# io

_2026-11-29T16:11Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

## Inside a container (ms, mean ± stddev of 5)

| operation | kaiten | docker |
|---|---:|---:|
| exec baseline (true) | 7.7 ± 0.4 | 163.9 ± 48.2 |
| read 124 MB binary, first time | 330.9 ± 5.2 | 160.1 ± 24.5 |
| read 124 MB binary, again | 15.5 ± 0.4 | 149.6 ± 6.6 |
| node -e 0, first in container | 560.1 ± 64.7 | 181.2 ± 6.3 |
| python imports (json asyncio http email sqlite3), first | 1853.1 ± 170.8 | 1565.0 ± 139.9 |
| python imports, again | 224.1 ± 4.9 | 388.2 ± 68.1 |
| find / (metadata walk), first | 110.3 ± 6.3 | 221.8 ± 44.4 |
| find / (metadata walk), again | 93.6 ± 28.3 | 170.6 ± 15.5 |
| ls -lR /usr (stat every file) | 58.4 ± 2.3 | 187.9 ± 44.0 |
| write 256 MB + fsync (overlay upper) | 237.5 ± 36.9 | 400.0 ± 52.1 |
| create + delete 2000 small files | 160.3 ± 29.2 | 275.2 ± 8.0 |
| copy-up: append 1 byte to 124 MB file | 354.4 ± 36.6 | 256.3 ± 30.1 |
