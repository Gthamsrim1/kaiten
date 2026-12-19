# ADR 0006: Volume snapshots have their own chunk store

Status: accepted

## Context

`kaiten volume snapshot` saves a volume before a risky change. Images already live in a deduplicated chunk store, which `prune` cleans by deleting every chunk no image refers to.

## Decision

- Snapshots use the same chunk format but a separate store, `snapshots/chunks` in the data folder. Only removing a snapshot cleans it, and only if every remaining snapshot can be read.
- Running containers that use the volume are paused during the copy, so all files belong to the same moment. If one cannot be paused, the snapshot is refused.
- Restoring writes a new directory first and then swaps it in. The data it replaces is saved as `before-restore`, one per volume.
- Restored files are written through `os.Root`, so links planted by a container cannot lead outside the volume.

## Alternatives considered

- **Sharing the image store.** It would save space only when a volume holds the same data as an image. A cleanup by an older kaiten, which does not know about snapshots, would delete them.
- **Copy-on-write clones of the files.** They are instant, but ext4 does not support them.

## Consequences

- The first snapshot reads the whole volume, and so does every later one, although only changed data is stored.
- Snapshots are on the same disk as the volume. They protect against mistakes, not against losing the disk.
