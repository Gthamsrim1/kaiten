#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"
SUITES=("$@")
[ ${#SUITES[@]} -gt 0 ] || SUITES=(footprint pull coldstart lifecycle io build dedup transfer compose vfs micro)

for s in "${SUITES[@]}"; do
	echo ">>> $s" >&2
	bash "$BENCH_DIR/$s.sh" >/dev/null || echo "!!! $s failed (see $OUT/$s.md)" >&2
done

{
	echo "# kaiten benchmark results"
	echo
	for s in "${SUITES[@]}"; do
		[ -f "$OUT/$s.md" ] && sed '1s/^# /## /; s/^## /### /' "$OUT/$s.md" && echo
	done
} >"$OUT/summary.md"
echo "wrote $OUT/summary.md" >&2
