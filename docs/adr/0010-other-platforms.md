# ADR 0010: Builds for other platforms

Status: accepted

## Context

`build --platform` and `FROM --platform` refused every platform except this machine's. Images were assumed to be native: one tag, one image.

## Decision

- A build has one target platform. Each stage uses its own `FROM --platform`, or the target.
- A base image pulled for another platform does not take the tag. `platforms.json` remembers it by name and platform, so `kaiten run alpine` keeps using the native image.
- The architecture is part of an image's ID only when it is not native, so existing IDs and build caches stay valid.
- Before a `RUN` for another architecture, kaiten reads `binfmt_misc`. The emulator must be registered with the `F` flag, because its file does not exist inside the container.

## Alternatives considered

- **Shipping QEMU.** It adds tens of megabytes, and registering it needs root.
- **Several platforms in one build.** It needs an image index in the store, in tags and in push.

## Consequences

- The built image takes the tag given with `-t`, whatever its platform. Use one tag for each platform.
- The variant (`arm/v7`) selects the base image and sets `TARGETVARIANT`, but is not recorded in the result.
- `run` and `pull` have no `--platform`. `run` warns when the image needs an emulator that is missing.
