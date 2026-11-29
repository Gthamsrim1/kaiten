# io

_2026-11-29T10:57Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.2.0_

## Inside a container (ms, mean ± stddev of 5)

| operation | kaiten | docker |
|---|---:|---:|
| exec baseline (true) | 8.0 ± 0.2 | 180.7 ± 47.6 |
| read 124 MB binary, first time | 367.0 ± 68.7 | 171.5 ± 17.7 |
| read 124 MB binary, again | 17.4 ± 1.2 | 155.6 ± 9.1 |
| node -e 0, first in container | 584.5 ± 70.9 | 254.4 ± 62.3 |
| python imports (json asyncio http email sqlite3), first | 1765.0 ± 138.6 | 1571.6 ± 191.9 |
| python imports, again | 265.1 ± 35.5 | 373.8 ± 45.5 |
| find / (metadata walk), first | 148.7 ± 69.8 | 220.7 ± 64.2 |
| find / (metadata walk), again | 55.8 ± 3.5 | 173.9 ± 13.1 |
| ls -lR /usr (stat every file) | 91.8 ± 39.4 | 184.2 ± 15.0 |
| write 256 MB + fsync (overlay upper) | 165.8 ± 8.9 | 381.6 ± 36.9 |
| create + delete 2000 small files | 60.5 ± 2.7 | 288.7 ± 35.5 |
| copy-up: append 1 byte to 124 MB file | 311.2 ± 26.9 | 388.3 ± 338.1 |
