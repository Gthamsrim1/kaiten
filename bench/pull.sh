#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"
report pull
IMAGES=(${IMAGES:-alpine nginx:alpine python:3-alpine redis:alpine postgres:16-alpine node:22-alpine})

export KAITEN_ROOT=$(mktemp -d "${TMPDIR:-/tmp}/kaiten-pull.XXXX")
trap 'rm -rf "$KAITEN_ROOT"' EXIT

if have_docker && [ "${DOCKER_COLD_PULL:-0}" = 1 ]; then
	docker rmi "${IMAGES[@]}" >/dev/null 2>&1 || true
fi
pulled=()
have_docker && trap 'rm -rf "$KAITEN_ROOT"; [ ${#pulled[@]} -gt 0 ] && docker rmi "${pulled[@]}" >/dev/null 2>&1' EXIT
dbefore=0
have_docker && dbefore=$(docker_images_mb)

echo "## Cold pull (network-bound; one run each)"
echo
echo "| image | kaiten s | docker s | kaiten disk after (MB, cumulative) |"
echo "|---|---:|---:|---:|"
kt=0
dt=0
for img in "${IMAGES[@]}"; do
	a=$(ms_of "$K" pull "$img")
	kt=$((kt + a))
	d="n/a"
	if have_docker; then
		if docker image inspect "$img" >/dev/null 2>&1; then
			d="already present"
		else
			d=$(ms_of docker pull -q "$img")
			pulled+=("$img")
			dt=$((dt + d))
			d=$(awk -v m="$d" 'BEGIN{printf "%.1f", m/1000}')
		fi
	fi
	echo "| $img | $(awk -v m="$a" 'BEGIN{printf "%.1f", m/1000}') | $d | $(dir_mb "$KAITEN_ROOT") |"
done
echo "| **total** | $(awk -v m="$kt" 'BEGIN{printf "%.1f", m/1000}') | $( [ "$dt" -gt 0 ] && awk -v m="$dt" 'BEGIN{printf "%.1f", m/1000}' || echo n/a) | |"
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
have_docker && echo "| docker, added by these pulls (\`docker system df\`, shared layers counted once) | $(awk -v a="$(docker_images_mb)" -v b="$dbefore" 'BEGIN{printf "%.1f", a-b}') |"
echo
echo "Chunk objects: $(find "$KAITEN_ROOT/objects" -type f | wc -l), layers: $(ls "$KAITEN_ROOT/layers" | wc -l)"
echo

echo "## Removing every image and reclaiming space"
echo
s=$(now_ms)
"$K" rmi "${IMAGES[@]}" | tail -1
echo
echo "kaiten rmi + GC of all images: $(($(now_ms) - s)) ms; left on disk: $(dir_mb "$KAITEN_ROOT") MB"
