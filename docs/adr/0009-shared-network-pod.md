# ADR 0009: One pod for all user-created networks, with a DNS server

Status: accepted

## Context

In v0.9.0 every network from `network create` had its own pod, and so its own user namespace. `network connect` needs a link between a running container and a second network. The kernel refuses to create one across two user namespaces unless the caller is root, which kaiten never is.

## Decision

- All user-created networks live in one pod, `_net`, as one bridge each. Containers on them share its user namespace, so a link can be added and removed while they run.
- Bridges have an address (`10.90.N.1`) but the pod does not forward packets, so networks stay separate. Containers on a network do not forward either.
- The pod process is also the DNS server. It finds the asking container by its source address, answers from that container's `/etc/hosts`, and passes other questions on through the pod's own pasta.
- Hardware addresses, also those of the bridges, are derived from IP addresses. Otherwise neighbours would send to the old one for up to a minute after a restart.
- A container from v0.9.0 moves to the new pod when it is next started.

## Alternatives considered

- **A DNS server inside each container's network, as in Docker.** Docker redirects port 53 with iptables. Without that, the server would take port 53 from containers that run their own.
- **Moving packets between namespaces in a user-space process.** Any container could join while running, but all its traffic would go through that process.
- **One user namespace for every container.** Also covers the default network, at the cost of isolation for everyone.

## Consequences

- A container on the default network has to be stopped before it can join one.
- Containers on different user-created networks now share a user namespace. They still have their own process, mount and network namespaces.
- After the upgrade, containers on a network that are still running cannot be reached by newly started ones until they are restarted; kaiten says so.
- Projects keep `/etc/hosts` only. A DNS server there would let a service restricted by `allow_net` send data out in its questions.
