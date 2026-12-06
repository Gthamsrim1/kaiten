# ADR 0001: Lazy pull for zstd:chunked images on run, create and up

Status: accepted (v0.7.0)

## Context

On a cold start, kaiten downloaded and stored the whole image before the container started. For `node:22-alpine` from a local registry that was about 2.5 s of pull before a 0.3 s start. Most of the pull was CPU: gunzip (about 1.5 s on one core) plus chunking and compressing into the chunk store. nerdctl with the nydus snapshotter started the same image in under 0.8 s, because it fetches only a small bootstrap before starting the container and reads the rest on demand.

Making gzip faster (Phase 1: decompress in its own goroutine) brought the pull to about 1.75 s. That is still well behind, so the remaining gap needs lazy loading.

## Decision

When `run`, `create` or `up` needs an image that is not stored, and a layer is `zstd:chunked`, kaiten does not download that layer. It fetches only the layer's table of contents and tar-split (a few hundred kB) and saves a *partial* layer record (`layers/<digest>.partial`, with the tar-split and diff ID in `.pending`). In that record each regular file carries its compressed byte ranges and per-chunk SHA-256 digests instead of chunk-store references. Files already in the chunk store, found by their content digest, are referenced as usual. Other commands (`pull`, `build`, `save`, `push`) keep pulling eagerly, and gzip layers are always pulled eagerly.

The shim mounts such an image with a lazy reader behind the FUSE filesystem:

- A read of a missing chunk claims a window of neighbouring missing chunks in blob order (1 MB, or 4 MB for prefetch) and fetches it with one HTTP range request. Each chunk is decompressed and checked against its digest, then written into a sparse staging file under `lazy/files/<file digest>`. Neighbouring small files arrive with the one being read.
- Opening a file of 1 MB or more prefetches all of it with up to 8 parallel windows.
- Other processes may have staged chunks already. Holes in the staging file (`SEEK_DATA`/`SEEK_HOLE`) mark chunks as missing, and data that is present is checked against its digest before it is trusted.
- Containers started with `--rm` mount their overlay with `volatile`, so tearing it down does not `syncfs` the staging data.

`run`, `create` and `up` then start a detached `kaiten __fill IMAGE` (nice 10, after a one second delay so it does not compete with start-up). For each partial layer it holds a per-layer lock (`locks/fill-<digest>`) and:

1. Fetches every chunk not yet staged.
2. Replays the tar-split over the staged files and checks the result against the image's diff ID.
3. Chunks the files into the store, records them in the file index, then writes the complete layer record and removes the partial record and the staging files.

Its progress is written to `lazy/status/<image>.json`, which the pulls tab shows. `pull`, `save`, `push`, `build` (COPY --from) and anything else that reads layer content directly finish a partial layer first, by running the fill in-process or waiting for the running one. `rmi` stops the fill of the image it removes. GC keeps partial records of live images and the chunks they reference, and removes staging files that no partial layer needs.

This change also fixes the existing zstd:chunked partial pull, which never succeeded on podman-written images. Podman's chunk entries have no `endOffset` (a chunk ends where the next one starts), zeros chunks are small frames, and the tar-split checksum lives in the TOC (`tarSplitDigest`) rather than in an annotation. Any of these made the old code fall back silently to a full download. An eager pull now uses ranges only when at least a quarter of the layer is already stored. Otherwise one full download is faster.

## Alternatives considered

- **Use nydus/RAFS or eStargz.** They would need a separate image conversion and a snapshotter; zstd:chunked is already produced by `podman push` and served by any OCI registry.
- **Read lazily straight into the chunk store.** The store's chunks are content-defined and recompressed, which needs whole-file context; staging the registry's own chunks keeps reads cheap and leaves chunking to the fill.
- **Lazy pull for gzip layers.** Gzip streams cannot be entered in the middle without a seek index, so each read would mean decompressing from the start of the layer.
- **Let the shim complete the image.** The fill would then die with the container; a separate detached process finishes the image even for short-lived containers.

## Consequences

- Cold `run` of zstd:chunked images costs the TOC plus what the container actually reads. On the local registry, `node -e 0` went from about 4 s to about 0.75 s and `python -c pass` to about 0.58 s.
- Until the fill finishes, a container reads its image over the network. If the registry becomes unreachable, reads of chunks that were never fetched fail with EIO. `kaiten pull IMAGE` completes the image explicitly.
- Content is checked per chunk against the TOC, and the TOC against its checksum in the manifest, so a container reads exactly what the manifest describes. Whether the TOC agrees with the layer's diff ID is known only once the fill finishes. Until then, an image whose TOC disagrees with its tar content (a deliberately malformed image) runs with the TOC's view. If the check fails, the fill deletes the partial layer, so the image must be pulled again. An eager pull checks the blob digest instead, which is bound to the same manifest.
- The container's shim fetches the chunks, from inside the network namespace it runs in. A shim that joins another namespace (a service of `up` on the default pod network, or `--network container:NAME`) can't reach a registry on the host's loopback, such as `localhost:5000`, from there, nor a resolver on it, such as systemd-resolved's `127.0.0.53`. In a pod with pasta, the shim resolves names through pasta's DNS forwarder, as the containers do, and the layers from a loopback registry are completed before the container starts, so only those aren't lazy. A pod without pasta, or another container's namespace, may have no route out at all, so there every partial layer is completed first.
- Staging takes up to the image's uncompressed size on disk until the fill finishes.
- The lazy reader and fill live in their own package, `internal/lazy` (8 files). The registry side adds `partial.go` (the table of contents, partial records and range access for the lazy reader) and `parts.go` (decoding a file's chunks from a range). That takes `internal/registry` from 11 to 13 non-test files, over the limit of 8. A later change should split it, for example into the client and auth, pull and push, and zstd:chunked.
