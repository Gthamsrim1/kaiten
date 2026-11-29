#!/usr/bin/env bash
set -e
ROOT=${ROOT:-$HOME/.cache/kaiten-dataset}
K=${KAITEN:-./kaiten}

rm -rf kaiten-data
"$K" vfs --repo kaiten-data import "$ROOT"
first=$(find kaiten-data/objects -type f | wc -l)
"$K" vfs --repo kaiten-data import "$ROOT"
second=$(find kaiten-data/objects -type f | wc -l)
echo "VFS objects after one import: $first, after two: $second (added $((second - first)))"

export KAITEN_ROOT=$(mktemp -d)
trap 'rm -rf "$KAITEN_ROOT" kaiten-data' EXIT
"$K" import "$ROOT" a >/dev/null
first=$(find "$KAITEN_ROOT/objects" -type f | wc -l)
"$K" import "$ROOT" b >/dev/null
second=$(find "$KAITEN_ROOT/objects" -type f | wc -l)
echo "Image chunks after one import: $first, after two: $second (added $((second - first)))"
rm -rf "$KAITEN_ROOT" kaiten-data
