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

export CONTAINERS_REGISTRIES_CONF=$BENCH_DIR/registries.conf
NB=${NYDUS_BENCH:-$HOME/.local/opt/nydus-bench}
NB_REG=localhost:${NB_PORT:-5001}/nb
NB_RESET=/usr/local/sbin/kaiten-bench-nydus-reset
nydus_ready() {
	[ -S /run/containerd-nydus/containerd-nydus-grpc.sock ] && sudo -n "$NB/bin/nerdctl" --version >/dev/null 2>&1 &&
		curl -sf "http://${NB_REG%/nb}/v2/" >/dev/null
}
nydus_reset() { sudo -n "$NB_RESET" >/dev/null 2>&1; }
unset DOCKER_HOST DOCKER_CONTEXT
ecmd() {
	case $1 in
	docker) echo "docker --context default" ;;
	docker-rootless) echo "docker --context rootless" ;;
	nydus) echo "$BENCH_DIR/nydus" ;;
	*) echo "$1" ;;
	esac
}
eng() {
	local e=$1
	shift
	$(ecmd "$e") "$@"
}
if [ -z "${BENCH_ENGINES+x}" ]; then
	BENCH_ENGINES="" BENCH_MISSING=""
	for e in ${ENGINES:-docker docker-rootless podman}; do
		if command -v "${e%%-*}" >/dev/null && eng "$e" info >/dev/null 2>&1; then
			BENCH_ENGINES+="$e "
		else
			BENCH_MISSING+="$e "
			echo "warning: $e is not reachable and is left out of the comparison" >&2
		fi
	done
	export BENCH_ENGINES BENCH_MISSING
fi
read -ra ENGINES <<<"$BENCH_ENGINES"
rootless() { [ "$1" != docker ]; }

compose_cmd() { case $1 in podman) echo podman-compose ;; *) echo "$(ecmd "$1") compose" ;; esac; }

daemon_pids() {
	case $1 in
	docker) pgrep -u 0 -x 'dockerd|containerd' ;;
	docker-rootless) tree_pids $(pgrep -u "$(id -u)" -x 'rootlesskit|docker-rootlesskit' | head -1) ;;
	podman) pgrep -u "$(id -u)" -f '^catatonit -P' ;;
	esac | tr '\n' ' '
}

runtime_pid() { ps -o ppid= -p "$(eng "$1" inspect -f '{{.State.Pid}}' "$2")" | tr -d ' '; }

mem_mb() {
	local e=$1
	shift
	if rootless "$e"; then pss_mb "$@"; else rss_mb "$@"; fi
}

header() {
	local h="| $1 | kaiten" s="|---|---:"
	shift
	for e in "${ENGINES[@]}" "$@"; do
		h+=" | $e"
		s+="|---:"
	done
	echo "$h |"
	echo "$s|"
}
cells() {
	local out="|" c
	for c in "$@"; do out+=" $c |"; done
	echo "$out"
}

hf_all() {
	local name=$1 args=$2 cmds=("$K $2") e
	shift 2
	for e in "${ENGINES[@]}"; do cmds+=("$(ecmd "$e") $args"); done
	hf "$name" "$@" "${cmds[@]}" | paste -sd'|' | sed 's/|/ | /g'
}

report() {
	exec > >(tee "$OUT/$1.md") 2>&1
	echo "# $1"
	echo
	echo "_$(date -u +%Y-%m-%dT%H:%MZ), $(uname -r), $(nproc) CPUs, kaiten $("$K" version | head -1 | cut -d' ' -f2)_"
	echo
	if [ -n "${BENCH_MISSING:-}" ]; then
		echo "_Not reachable, left out: ${BENCH_MISSING% }_"
		echo
	fi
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
    print("%.1f ± %.1f" % (r["mean"] * 1000, (r["stddev"] or 0) * 1000))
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

images_mb() {
	eng "$1" system df --format '{{.Type}} {{.Size}}' 2>/dev/null | awk '$1=="Images" {print $2}' | python3 -c '
import re, sys
s = sys.stdin.read().strip()
m = re.match(r"([\d.]+)\s*([kMGT]?B)", s)
if not m:
    print("n/a")
    sys.exit(0)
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

cleanup_engines() {
	local e
	for e in "${ENGINES[@]}"; do eng "$e" rm -f "$@" >/dev/null 2>&1; done
	true
}

cleanup_kaiten() { k ps -aq | xargs -r "$K" rm -f >/dev/null 2>&1 || true; }
