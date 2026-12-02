#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"
report pull
IMAGES=(${IMAGES:-alpine nginx:alpine python:3-alpine redis:alpine postgres:16-alpine node:22-alpine})

export KAITEN_ROOT=$(mktemp -d "${TMPDIR:-/tmp}/kaiten-pull.XXXX")

COLD_PULL=${COLD_PULL:-${DOCKER_COLD_PULL:-0}}
declare -A before total pulled
cleanup() {
	rm -rf "$KAITEN_ROOT"
	for e in "${ENGINES[@]}"; do
		[ -n "${pulled[$e]:-}" ] && eng "$e" rmi ${pulled[$e]} >/dev/null 2>&1
	done
	true
}
trap cleanup EXIT
for e in "${ENGINES[@]}"; do
	if [ "$COLD_PULL" = 1 ]; then
		for img in "${IMAGES[@]}"; do eng "$e" rmi -f "$img" >/dev/null 2>&1; done
	fi
	before[$e]=$(images_mb "$e")
	total[$e]=0
done

secs() { awk -v m="$1" 'BEGIN{printf "%.1f", m/1000}'; }

echo "## Cold pull (network-bound; one run each)"
echo
header image "kaiten disk after (MB, cumulative)"
kt=0
for img in "${IMAGES[@]}"; do
	a=$(ms_of "$K" pull "$img")
	if [ "$a" = FAILED ]; then
		out=(FAILED)
	else
		kt=$((kt + a))
		out=("$(secs "$a")")
	fi
	for e in "${ENGINES[@]}"; do
		if eng "$e" image inspect "$img" >/dev/null 2>&1; then
			if [ "$COLD_PULL" = 1 ]; then out+=("not removed"); else out+=("already present"); fi
			continue
		fi
		d=$(ms_of eng "$e" pull -q "$img")
		if [ "$d" = FAILED ]; then
			out+=(FAILED)
			continue
		fi
		pulled[$e]+="$img "
		total[$e]=$((total[$e] + d))
		out+=("$(secs "$d")")
	done
	cells "$img" "${out[@]}" "$(dir_mb "$KAITEN_ROOT")"
done
out=("$(secs "$kt")")
for e in "${ENGINES[@]}"; do out+=("$(secs "${total[$e]}")"); done
cells "**total**" "${out[@]}" ""
echo

logical=$(python3 -c '
import glob, json, os, sys
t = 0
for f in glob.glob(os.path.join(sys.argv[1], "images", "*.json")):
    d = json.load(open(f))
    if not d.get("Intermediate"):
        t += d.get("Size", 0)
print("%.1f" % (t / 1048576))' "$KAITEN_ROOT")
echo "## Disk usage for all ${#IMAGES[@]} images"
echo
echo "| | MB |"
echo "|---|---:|"
echo "| uncompressed image size (sum) | $logical |"
echo "| kaiten on disk (apparent bytes) | $(dir_mb "$KAITEN_ROOT") |"
echo "| kaiten on disk (allocated blocks) | $(dir_alloc_mb "$KAITEN_ROOT") |"
echo "| kaiten chunk objects | $(dir_mb "$KAITEN_ROOT/objects") |"
echo "| kaiten layer + image metadata | $(awk -v a="$(dir_mb "$KAITEN_ROOT/layers")" -v b="$(dir_mb "$KAITEN_ROOT/images")" 'BEGIN{printf "%.1f", a+b}') |"
for e in "${ENGINES[@]}"; do
	echo "| $e, added by these pulls (\`system df\`, shared layers counted once) | $(awk -v a="$(images_mb "$e")" -v b="${before[$e]}" 'BEGIN{printf "%.1f", a-b}') |"
done
echo
echo "Chunk objects: $(find "$KAITEN_ROOT/objects" -type f | wc -l), layers: $(ls "$KAITEN_ROOT/layers" | wc -l)"
echo

echo "## Removing every image and reclaiming space"
echo
s=$(now_ms)
"$K" rmi "${IMAGES[@]}" | tail -1
echo
echo "kaiten rmi + GC of all images: $(($(now_ms) - s)) ms; left on disk: $(dir_mb "$KAITEN_ROOT") MB"
