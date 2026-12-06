# coldstart

_2026-12-06T15:42Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.7.0_

## Cold start: the image is not stored (median of 3; time to exit · MB fetched from the registry)

| command | kaiten (gzip) | kaiten (zstd:chunked, lazy) | docker | docker-rootless | podman | nydus |
|---|---:|---:|---:|---:|---:|---:|
| `alpine true` | 346 ms · 3.7 MB | 226 ms · 1.5 MB | 763 ms · 3.7 MB | FAILED | 741 ms · 3.7 MB | 657 ms · 3.7 MB |
| `python -c pass` | 940 ms · 18.8 MB | 589 ms · 6.3 MB | 2240 ms · 18.8 MB | FAILED | 1769 ms · 18.8 MB | 841 ms · 18.7 MB |
| `node -e 0` | 2699 ms · 58.5 MB | 858 ms · 44.5 MB | 4869 ms · 58.6 MB | FAILED | 4103 ms · 58.5 MB | 1005 ms · 54.6 MB |
| read the 124 MB node binary | 2756 ms · 58.5 MB | 692 ms · 44.2 MB | 4482 ms · 58.6 MB | FAILED | 3871 ms · 58.5 MB | 904 ms · 54.6 MB |

Every engine pulls from the same registry on localhost:5001 (bench/nydus-setup.sh), in the
format it reads best: gzip for kaiten (gzip), docker and podman; zstd:chunked for kaiten's
lazy pull; RAFS (nydusify) for nerdctl with the nydus snapshotter. kaiten starts from an
empty store each run and podman from an empty --root; docker has alpine, python, node and
the build suite's bench-df removed under every name first, so no layer is already stored.
Lazy engines keep fetching after the command exits (kaiten's background fill is stopped
between runs), so their MB is what the command itself needed. nydus runs as root through
sudo, whose start-up is included. docker-rootless pulls from inside its own network
namespace, where the host's localhost registry is unreachable, so it shows FAILED.
