#!/usr/bin/env bash
set -euo pipefail

BENCH_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
REPO=$(cd "$BENCH_DIR/.." && pwd)
K=${KAITEN:-$REPO/kaiten}
export KAITEN_ROOT=${KAITEN_ROOT:-$HOME/.cache/kaiten-bench}
export TMPDIR=${BENCH_TMP:-$HOME/.cache/kaiten-bench-tmp}
mkdir -p "$TMPDIR"
OUT=${BENCH_OUT:-$BENCH_DIR/results}
RUNS=${RUNS:-10}
mkdir -p "$OUT"

[ -x "$K" ] || (cd "$REPO" && go build -ldflags="-s -w" -o kaiten ./cmd/kaiten)

k() { "$K" "$@" 2> >(grep -v 'newuidmap not found' >&2); }

have_docker() { command -v docker >/dev/null && docker info >/dev/null 2>&1; }

report() {
	exec > >(tee "$OUT/$1.md") 2>&1
	echo "# $1"
	echo
	echo "_$(date -u +%Y-%m-%dT%H:%MZ), $(uname -r), $(nproc) CPUs, kaiten $("$K" version | cut -d' ' -f2)_"
	echo
}

now_ms() { date +%s%3N; }

ms_of() {
	local s
	s=$(now_ms)
	if ! "$@" >/dev/null 2>&1; then
		echo FAILED
		return 0
	fi
	echo $(($(now_ms) - s))
}

median() { sort -n | awk '{a[NR]=$1} END {print (NR%2 ? a[(NR+1)/2] : (a[NR/2]+a[NR/2+1])/2)}'; }

hf() {
	local name=$1
	shift
	hyperfine -N --style none --runs "$RUNS" --export-json "$OUT/$name.json" "$@" >/dev/null 2>&1 || {
		echo "hyperfine failed for $name" >&2
		return 1
	}
	python3 -c '
import json, sys
for r in json.load(open(sys.argv[1]))["results"]:
    print("%.1f ± %.1f" % (r["mean"] * 1000, r["stddev"] * 1000))
' "$OUT/$name.json"
}

rss_mb() { ps -o rss= -p "$(echo "$@" | tr ' ' ',')" | awk '{s+=$1} END {printf "%.1f", s/1024}'; }

pss_mb() {
	local total=0 p v
	for p in "$@"; do
		v=$(awk '/^Pss:/ {print $2}' "/proc/$p/smaps_rollup" 2>/dev/null || echo 0)
		total=$((total + v))
	done
	awk -v t="$total" 'BEGIN {printf "%.1f", t/1024}'
}

mb() { awk -v b="$1" 'BEGIN {printf "%.1f", b/1048576}'; }

dir_mb() { du -sb "$1" 2>/dev/null | awk '{printf "%.1f", $1/1048576}'; }
dir_alloc_mb() { du -s -B1 "$1" 2>/dev/null | awk '{printf "%.1f", $1/1048576}'; }

docker_images_mb() {
	docker system df --format '{{.Type}} {{.Size}}' | awk '$1=="Images" {print $2}' | python3 -c '
import re, sys
s = sys.stdin.read().strip()
m = re.match(r"([\d.]+)\s*([kMGT]?B)", s)
mult = {"B": 1, "kB": 1e3, "MB": 1e6, "GB": 1e9, "TB": 1e12}[m.group(2)]
print("%.1f" % (float(m.group(1)) * mult / 1048576))'
}

tree_pids() {
	ps -eo pid=,ppid= | awk -v roots="$*" '
		BEGIN { n = split(roots, r, " "); for (i = 1; i <= n; i++) keep[r[i]] = 1 }
		{ parent[$1] = $2 }
		END {
			do { changed = 0
				for (p in parent) if (!(p in keep) && (parent[p] in keep)) { keep[p] = 1; changed = 1 }
			} while (changed)
			for (p in keep) print p
		}' | tr '\n' ' '
}

kaiten_shims() {
	pgrep -a -u "$(id -u)" -f -- "__shim " | while read -r pid _ _ id _; do
		[ -d "$KAITEN_ROOT/containers/$id" ] && echo "$pid"
	done
	true
}

cleanup_kaiten() { k ps -aq | xargs -r "$K" rm -f >/dev/null 2>&1 || true; }
