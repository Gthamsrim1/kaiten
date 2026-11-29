#!/usr/bin/env bash
set -e
ROOT=${ROOT:-$HOME/.cache/kaiten-dataset}
K=${KAITEN:-./kaiten}

export KAITEN_ROOT=$(mktemp -d)
trap 'rm -rf "$KAITEN_ROOT" kaiten-data' EXIT
"$K" pull alpine >/dev/null
"$K" import "$ROOT" bench-data >/dev/null
printf 'name: lazy\nimages:\n  big:\n    from: alpine\n    steps:\n      - copy: --from=bench-data:latest /data /data\n' >"$KAITEN_ROOT/kaiten.yml"
(cd "$KAITEN_ROOT" && "$K" build >/dev/null)
hyperfine --warmup 3 -N "$K run --rm --network none alpine true" "$K run --rm --network none lazy-big true"
rm -rf "$KAITEN_ROOT"
