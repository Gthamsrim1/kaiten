# footprint

_2026-12-02T14:25Z, 7.1.5+kali-amd64, 16 CPUs, kaiten 0.4.0_

## Install size

| | MB |
|---|---:|
| kaiten (one binary) | 9.2 |
| docker (docker dockerd containerd containerd-shim-runc-v2 runc docker-proxy docker-init ctr docker-buildx ) | 264.7 |
| docker-rootless (docker dockerd containerd containerd-shim-runc-v2 runc docker-proxy docker-init ctr rootlesskit slirp4netns docker-buildx dockerd-rootless.sh ) | 274.9 |
| podman (podman conmon runc catatonit aardvark-dns netavark netavark-connection-tester netavark-dhcp-proxy-client catatonit podman-testing quadlet rootlessport ) | 113.4 |

## Idle memory (no containers running)

| | RSS MB | processes |
|---|---:|---|
| kaiten | 0 | none |
| docker | 148.7 | containerd, dockerd |
| docker-rootless | 190.5 | containerd, dockerd, exe, rootlesskit, slirp4netns |
| podman | 0.7 | catatonit |

## One idle container (alpine sleep, measured after 12 s)

| | runtime RSS MB | runtime PSS MB | container process RSS MB | daemons grew MB |
|---|---:|---:|---:|---:|
| kaiten (shim, includes the FUSE image server) | 13.6 | 8.6 | 0.9 | 0 |
| docker (containerd-shim) | 21.1 | n/a (root) | 0.9 | 0.4 |
| docker-rootless (containerd-shim) | 21.0 | 19.4 | 1.0 | 0.6 |
| podman (conmon) | 2.1 | 0.4 | 1.0 | 0.0 |

## 10 concurrent containers (alpine sleep, memory measured after 12 s)

| | start all (ms) | runtime MB total | per container MB | stop+remove all (ms) |
|---|---:|---:|---:|---:|
| kaiten (PSS of shims) | 774 | 51.1 | 5.1 | 65 |
| docker (RSS of runtime processes + daemon growth, plus 162.8 MB of daemons) | 2216 | 212.4 | 21.2 | 184 |
| docker-rootless (PSS of runtime processes + daemon growth, plus 202.2 MB of daemons) | 2358 | 89.9 | 9.0 | 187 |
| podman (PSS of runtime processes + daemon growth, plus 0.7 MB of daemons) | 2384 | 2.8 | 0.3 | 477 |
