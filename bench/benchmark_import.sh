#!/usr/bin/env bash
set -e
ROOT=${ROOT:-$HOME/.cache/kaiten-dataset}
K=${KAITEN:-./kaiten}

rm -rf kaiten-data
hyperfine --warmup 1 --prepare 'rm -rf kaiten-data' "$K vfs --repo kaiten-data import $ROOT"
echo "VFS objects: $(find kaiten-data/objects -type f | wc -l), repository: $(du -sh kaiten-data | cut -f1)"

export KAITEN_ROOT=$(mktemp -d)
trap 'rm -rf "$KAITEN_ROOT" kaiten-data' EXIT
hyperfine --warmup 1 "$K import $ROOT bench-data"
echo "Image store: $(du -sh "$KAITEN_ROOT" | cut -f1)"
rm -rf "$KAITEN_ROOT" kaiten-data
