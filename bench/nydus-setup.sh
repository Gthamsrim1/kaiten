#!/usr/bin/env bash
set -euo pipefail

BENCH_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
K=${KAITEN:-$BENCH_DIR/../kaiten}
NB=${NYDUS_BENCH:-$HOME/.local/opt/nydus-bench}
PORT=${NB_PORT:-5001}
REG=localhost:$PORT/nb
DATA=${NB_DATA:-$HOME/.cache/kaiten-nbreg-data}
IMAGES=(${NB_IMAGES:-alpine python:3-alpine node:22-alpine})
export KAITEN_ROOT=${NB_ROOT:-$HOME/.cache/kaiten-nbreg}

if ! curl -sf "http://localhost:$PORT/v2/" >/dev/null; then
	mkdir -p "$DATA"
	"$K" rm -f nbreg >/dev/null 2>&1 || true
	"$K" run -d --name nbreg --restart always --network host -v "$DATA:/var/lib/registry" \
		-e REGISTRY_HTTP_ADDR=127.0.0.1:$PORT registry:2 >/dev/null
	for _ in $(seq 50); do curl -sf "http://localhost:$PORT/v2/" >/dev/null && break; sleep 0.2; done
fi

has() { curl -sf -o /dev/null -H 'Accept: application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json' "http://localhost:$PORT/v2/nb/${1%%:*}/manifests/${1#*:}"; }

for img in "${IMAGES[@]}"; do
	[[ $img == *:* ]] || img+=:latest
	if ! has "$img"; then
		podman pull -q "docker.io/library/$img" >/dev/null
		podman push -q --tls-verify=false --compression-format gzip --force-compression "docker.io/library/$img" "$REG/$img"
	fi
	if ! has "$img-zstdchunked"; then
		podman pull -q "docker.io/library/$img" >/dev/null
		podman push -q --tls-verify=false --compression-format zstd:chunked --force-compression "docker.io/library/$img" "$REG/$img-zstdchunked"
	fi
	if ! has "$img-nydus"; then
		mkdir -p "$NB/work"
		"$NB/bin/nydusify" convert --nydus-image "$NB/bin/nydus-image" --source "$REG/$img" --target "$REG/$img-nydus" \
			--source-insecure --target-insecure --work-dir "$NB/work" >"$NB/convert-${img/:/-}.log" 2>&1
	fi
	echo "$REG/$img: gzip, zstd:chunked, nydus"
done
