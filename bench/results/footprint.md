# footprint

_2026-12-06T15:33Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.7.0_

## Install size

| | MB |
|---|---:|
| kaiten (one binary) | 12.3 |
| docker (docker dockerd containerd containerd-shim-runc-v2 runc docker-proxy docker-init ctr docker-buildx ) | 264.7 |
| docker-rootless (docker dockerd containerd containerd-shim-runc-v2 runc docker-proxy docker-init ctr rootlesskit slirp4netns docker-buildx dockerd-rootless.sh ) | 274.9 |
| podman (podman conmon runc catatonit aardvark-dns netavark netavark-connection-tester netavark-dhcp-proxy-client catatonit podman-testing quadlet rootlessport ) | 113.4 |

## Idle memory (no containers running)

| | RSS MB | processes |
|---|---:|---|
| kaiten | 0 | none |
| docker | 136.6 | containerd, dockerd |
| docker-rootless | 133.5 | containerd, dockerd, exe, rootlesskit, slirp4netns |
| podman | 0.2 | catatonit |

## One idle container (alpine sleep, measured after 12 s)

| | runtime RSS MB | runtime PSS MB | container process RSS MB | daemons grew MB |
|---|---:|---:|---:|---:|
| kaiten (shim, includes the FUSE image server) | 15.4 | 13.9 | 0.9 | 0 |
| docker (containerd-shim) | 17.3 | n/a (root) | 0.9 | 0.4 |
| docker-rootless (containerd-shim) | 17.2 | 15.6 | 1.0 | 2.9 |
| podman (conmon) | 2.0 | 0.4 | 1.0 | 0.0 |

## 10 concurrent containers (alpine sleep, memory measured after 12 s)

| | start all (ms) | runtime MB total | per container MB | stop+remove all (ms) |
|---|---:|---:|---:|---:|
| kaiten (PSS of shims) | 1114 | 55.3 | 5.5 | 27 |
| docker (RSS of runtime processes + daemon growth, plus 147.0 MB of daemons) | 2646 | 182.0 | 18.2 | 220 |
| docker-rootless (PSS of runtime processes + daemon growth, plus 154.1 MB of daemons) | 3375 | 66.6 | 6.7 | 294 |
| podman (PSS of runtime processes + daemon growth, plus 0.2 MB of daemons) | 3106 | 2.7 | 0.3 | 682 |
