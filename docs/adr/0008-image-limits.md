# ADR 0008: Limits on what an image may unpack to

Status: accepted

## Context

A small download can unpack to terabytes or to millions of files, and fill the disk or the memory.

## Decision

- One budget covers all layers of an image: 64 GB, 1,000,000 files, and 512 MB of names and attributes. It also covers an archive given to `load`, `import` or `ADD`.
- Layers that are already stored count too. Otherwise a refused image would get further with every retry.
- For zstd:chunked layers the table of contents is charged before anything is downloaded, so lazy starts are covered.
- Unpacking also stops when less than 256 MB of the disk is left, checked every 32 MB.
- `KAITEN_MAX_IMAGE_GB` and `KAITEN_MAX_IMAGE_FILES` change the first two limits.

## Alternatives considered

- **Only a size limit.** Any limit that allows large images is larger than the free space on many disks.
- **Refusing an image larger than the free space.** Compression and shared chunks often make it fit.

## Consequences

- Layers unpacked before a refusal stay until `kaiten system prune`.
- The background download of a lazy image does not check the free space.
- Files a container writes, and `RUN` steps, are not limited.
