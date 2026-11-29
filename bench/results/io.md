# io

_2026-11-29T18:40Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.3.2_

## Inside a container (ms, mean ± stddev of 5)

| operation | kaiten | docker |
|---|---:|---:|
| exec baseline (true) | 8.2 ± 0.6 | 143.4 ± 7.5 |
| read 124 MB binary, first time | 307.3 ± 19.7 | 143.8 ± 6.0 |
| read 124 MB binary, again | 16.5 ± 1.8 | 153.9 ± 5.9 |
| node -e 0, first in container | 565.8 ± 36.5 | 198.9 ± 18.8 |
| python imports (json asyncio http email sqlite3), first | 1701.5 ± 104.8 | 1354.4 ± 43.6 |
| python imports, again | 225.3 ± 19.2 | 324.4 ± 6.2 |
| find / (metadata walk), first | 107.2 ± 6.6 | 205.5 ± 51.0 |
| find / (metadata walk), again | 67.0 ± 5.0 | 187.9 ± 41.0 |
| ls -lR /usr (stat every file) | 58.4 ± 3.3 | 160.2 ± 9.2 |
| write 256 MB + fsync (overlay upper) | 247.9 ± 40.0 | 347.9 ± 7.6 |
| create + delete 2000 small files | 159.7 ± 47.2 | 276.8 ± 16.3 |
| copy-up: append 1 byte to 124 MB file | 336.4 ± 26.3 | 240.8 ± 18.2 |
