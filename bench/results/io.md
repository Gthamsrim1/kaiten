# io

_2026-12-06T15:50Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.7.0_

## Inside a container (ms, mean ± stddev of 5)

| operation | kaiten | docker | docker-rootless | podman |
|---|---:|---:|---:|---:|
| exec baseline (true) | 20.9 ± 1.7 | 148.4 ± 8.2 | 151.8 ± 6.2 | 236.6 ± 13.4 |
| read 124 MB binary, first time | 347.4 ± 37.5 | 173.8 ± 15.4 | 161.1 ± 8.3 | 252.6 ± 9.5 |
| read 124 MB binary, again | 25.5 ± 0.7 | 165.8 ± 14.9 | 172.2 ± 7.8 | 245.5 ± 13.1 |
| node -e 0, first in container | 249.3 ± 49.9 | 227.6 ± 15.8 | 218.8 ± 8.1 | 272.5 ± 9.4 |
| python imports (json asyncio http email sqlite3), first | 1968.5 ± 134.2 | 1770.3 ± 106.9 | 1816.4 ± 88.6 | 1888.4 ± 74.1 |
| python imports, again | 313.9 ± 5.4 | 374.3 ± 12.6 | 427.1 ± 41.7 | 573.0 ± 102.9 |
| find / (metadata walk), first | 187.5 ± 40.1 | 198.0 ± 9.5 | 234.8 ± 10.9 | 319.1 ± 84.8 |
| find / (metadata walk), again | 108.1 ± 13.6 | 182.8 ± 4.2 | 176.2 ± 10.7 | 244.1 ± 13.3 |
| ls -lR /usr (stat every file) | 123.4 ± 19.5 | 192.8 ± 7.6 | 200.6 ± 17.2 | 260.7 ± 21.2 |
| write 256 MB + fsync (overlay upper) | 304.7 ± 32.5 | 1024.2 ± 884.3 | 439.7 ± 45.3 | 480.3 ± 12.0 |
| create + delete 2000 small files | 203.0 ± 15.5 | 317.6 ± 6.1 | 295.9 ± 15.4 | 408.0 ± 24.6 |
| copy-up: append 1 byte to 124 MB file | 315.4 ± 37.5 | 269.2 ± 14.7 | 287.5 ± 4.5 | 321.5 ± 35.6 |
