# ADR 0007: `--allow-net` relays names instead of filtering traffic

Status: accepted

## Context

Untrusted code and AI agents often need one or two sites, not the whole internet and the local network.

## Decision

- A container run with `--allow-net` gets a network namespace with only loopback. Everything else is blocked because there is no route, not because of a rule.
- Each allowed name gets its own loopback address in the container's `/etc/hosts`. The shim listens there inside the container's network, looks the name up on the host and passes the bytes on. TLS stays end to end.
- The address is checked when the connection is made, so a name cannot change between the check and the use. The host's own addresses and private, link-local and reserved ranges are refused.

## Alternatives considered

- **A proxy through `HTTP_PROXY`.** Programs that ignore it, ssh and databases get nothing.
- **Firewall rules by IP address.** They need nftables, and many sites share addresses.

## Consequences

- Exact names and TCP only. Ports cannot be published.
- An allowed site can receive whatever the container sends it.
- A server in the container cannot listen on all addresses on a port that is also allowed, such as 80 or 443.

## In projects (v0.9.1)

- A service with `allow_net` keeps its loopback-only namespace and gets one interface per project network. There is no default route, so it reaches the other services and nothing beyond them. A project with such a service always uses separate networks.
- Containers on a shared network have IP forwarding turned off. A new namespace inherits the host's setting, which Docker turns on, and a neighbour would then forward the restricted service's packets to the internet.
- Compose files use `x-allow-net`, because Compose reserves `x-` for extensions. Near misses such as `allow_net` are errors, not warnings, and so is an empty list: either would leave the service unrestricted.
