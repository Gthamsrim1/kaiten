#!/usr/bin/env bash
set -e

ROOT=${ROOT:-$HOME/.cache/kaiten-dataset}
FILES=${FILES:-5000}
SIZE_MB=${SIZE_MB:-1}

rm -rf "$ROOT"
mkdir -p "$ROOT/data"

echo "Generating $FILES x ${SIZE_MB} MB dataset in $ROOT..."
for i in $(seq 1 "$FILES"); do
    dd if=/dev/urandom of="$ROOT/data/$i.bin" bs=1M count="$SIZE_MB" status=none
done

find "$ROOT" -type f | wc -l
du -sh "$ROOT"
