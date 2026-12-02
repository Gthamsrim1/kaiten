#!/usr/bin/env bash
set -euo pipefail
VERSION=${1:?usage: source-tarball.sh VERSION OUTDIR}
OUT=$(mkdir -p "${2:?usage: source-tarball.sh VERSION OUTDIR}" && cd "$2" && pwd)
ROOT=$(git rev-parse --show-toplevel)
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
git -C "$ROOT" archive --format=tar --prefix="kaiten-$VERSION/" HEAD | tar -x -C "$WORK"
(cd "$WORK/kaiten-$VERSION" && go mod vendor)
tar -C "$WORK" --sort=name --owner=0 --group=0 --numeric-owner --mtime="@$(git -C "$ROOT" log -1 --format=%ct)" \
	-czf "$OUT/kaiten-$VERSION.tar.gz" "kaiten-$VERSION"
echo "$OUT/kaiten-$VERSION.tar.gz"
