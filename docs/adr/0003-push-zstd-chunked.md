# ADR 0003: `kaiten push --compression zstd:chunked`

Status: accepted (v0.7.0)

## Context

Lazy start (ADR 0001) needs zstd:chunked layers, and only `podman push --compression-format zstd:chunked` produced them. Images that kaiten builds and pushes were gzip, so they could not start lazily anywhere.

## Decision

`kaiten push --compression zstd:chunked` writes each layer in the format podman (containers/storage) writes:

- The blob is one valid zstd stream of the layer's tar. Tar headers and padding are in their own frames, and every chunk of a file's content is its own frame. The chunks are the chunk store's content-defined chunks (16–256 KB), so a chunk's digest is the hash the store already has.
- After the tar come three zstd skippable frames, which plain zstd decoders ignore: the table of contents (`{"version":1,"entries":[...],"tarSplitDigest":...}`, zstd-compressed), the tar-split (zstd-compressed), and podman's 64-byte footer.
- The layer descriptor carries the `manifest-position`, `manifest-checksum`, `tarsplit-position` and `tarsplit-checksum` annotations, with media type `application/vnd.oci.image.layer.v1.tar+zstd`.

The uncompressed tar is byte for byte the tar of a gzip push, so diff IDs and the image ID do not change. Push remembers each file of 16 KB or more by its digest, so pulling the image back on the same machine downloads nothing. The blob index remembers the media type and annotations, and a push reuses an uploaded blob only when it was uploaded in the requested format.

gzip stays the default.

## Alternatives considered

- **Make zstd:chunked the default.** Docker before 23 and older containerd cannot pull zstd layers, and the blobs are larger (below).
- **Merge store chunks into larger frames (at least 256 KB).** This saved under 2% of the blob size.
- **A higher zstd level.** `SpeedBetterCompression` saved about 2% and made push 40% slower.

## Consequences

- Images pushed this way start lazily with kaiten, and podman pulls them partially ("Retrieved partial blob"). Docker 23+ pulls them as plain zstd. All three run them.
- For python:3-alpine the largest layer is 17.2 MB, against 15.4 MB as gzip and 16.2 MB from podman. Each file is compressed on its own, so no context is shared across files, and klauspost's default level compresses less than podman's. Push took 1.6 s, against 1.8 s for gzip.
- Pushes that mount or skip existing blobs are unaffected for gzip. A zstd:chunked push of a layer last pushed as gzip encodes and uploads it again.
