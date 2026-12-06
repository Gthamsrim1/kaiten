#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"
report coldstart
COLD_RUNS=${COLD_RUNS:-3}
REGROOT=${NB_ROOT:-$HOME/.cache/kaiten-nbreg}
CR=$TMPDIR/kaiten-cold
PR=$TMPDIR/podman-cold
trap 'stop_fills; rm -rf "$CR"; podman unshare rm -rf "$PR"' EXIT

bash "$BENCH_DIR/nydus-setup.sh" >/dev/null || {
	echo "bench/nydus-setup.sh failed: the local registry on ${NB_REG%/nb} is needed"
	exit 1
}

reg_bytes() {
	KAITEN_ROOT=$REGROOT "$K" logs --since "$1" nbreg 2>&1 |
		awk -F'http.response.written=' '/response completed/ && NF > 1 { split($2, a, " "); s += a[1] } END { printf "%d", s }'
}

stop_fills() {
	pkill -u "$(id -u)" -f '^/proc/self/exe __fill' || true
	for _ in $(seq 50); do pgrep -u "$(id -u)" -f '^/proc/self/exe __fill' >/dev/null || break; sleep 0.1; done
}

ref_for() {
	case $1 in
	kaiten) echo "$NB_REG/$2" ;;
	kaiten-lazy) echo "$NB_REG/$2-zstdchunked" ;;
	nydus) echo "$2" ;;
	*) echo "$NB_REG/$2" ;;
	esac
}

prepare() {
	case $1 in
	kaiten*) stop_fills && rm -rf "$CR" && mkdir -p "$CR" ;;
	nydus) eng nydus rmi -f "$2" >/dev/null 2>&1; nydus_reset ;;
	podman) podman unshare rm -rf "$PR" ;;
	*)
		local i
		for i in alpine:latest python:3-alpine node:22-alpine; do
			eng "$1" rmi -f "$NB_REG/$i" "$i" "docker.io/library/$i" >/dev/null 2>&1 || true
		done
		eng "$1" rmi -f bench-df:latest localhost/bench-df:latest >/dev/null 2>&1 || true
		;;
	esac
}

run_cold() {
	local e=$1 r=$2
	shift 2
	case $e in
	kaiten*) KAITEN_ROOT=$CR "$K" run --rm --network none "$r" "$@" ;;
	podman) podman --root "$PR/root" --runroot "$PR/run" run --tls-verify=false --rm --network none "$r" "$@" ;;
	*) eng "$e" run --rm --network none "$r" "$@" ;;
	esac
}

cold() {
	local e=$1 img=$2 r t=() b=() s b0
	shift 2
	r=$(ref_for "$e" "$img")
	for _ in $(seq "$COLD_RUNS"); do
		prepare "$e" "$r" || {
			echo "n/a"
			return 0
		}
		sync
		b0=$(date -u +%Y-%m-%dT%H:%M:%S.%NZ)
		s=$(now_ms)
		if ! run_cold "$e" "$r" "$@" >/dev/null 2>&1; then
			echo FAILED
			return 0
		fi
		t+=($(($(now_ms) - s)))
		[[ $e == kaiten-lazy ]] && stop_fills
		sleep 1
		b+=("$(reg_bytes "$b0")")
	done
	echo "$(printf '%s\n' "${t[@]}" | median) ms · $(printf '%s\n' "${b[@]}" | median | awk '{printf "%.1f", $1/1048576}') MB"
}

COLS=(kaiten kaiten-lazy "${ENGINES[@]}")
if nydus_ready; then
	COLS+=(nydus)
else
	echo "warning: nydus is not set up (see bench/README.md) and is left out of the cold start comparison" >&2
fi
echo "## Cold start: the image is not stored (median of $COLD_RUNS; time to exit · MB fetched from the registry)"
echo
h="| command | kaiten (gzip) | kaiten (zstd:chunked, lazy)" sep="|---|---:|---:"
for e in "${COLS[@]:2}"; do
	h+=" | $e"
	sep+="|---:"
done
echo "$h |"
echo "$sep|"
row() {
	local label=$1 out=() e
	shift
	for e in "${COLS[@]}"; do out+=("$(cold "$e" "$@")"); done
	cells "$label" "${out[@]}"
}
row "\`alpine true\`" alpine:latest true
row "\`python -c pass\`" python:3-alpine python -c pass
row "\`node -e 0\`" node:22-alpine node -e 0
row "read the 124 MB node binary" node:22-alpine sh -c 'cat /usr/local/bin/node >/dev/null'
echo
cat <<EOF
Every engine pulls from the same registry on ${NB_REG%/nb} (bench/nydus-setup.sh), in the
format it reads best: gzip for kaiten (gzip), docker and podman; zstd:chunked for kaiten's
lazy pull; RAFS (nydusify) for nerdctl with the nydus snapshotter. kaiten starts from an
empty store each run and podman from an empty --root; docker has alpine, python, node and
the build suite's bench-df removed under every name first, so no layer is already stored.
Lazy engines keep fetching after the command exits (kaiten's background fill is stopped
between runs), so their MB is what the command itself needed. nydus runs as root through
sudo, whose start-up is included. docker-rootless pulls from inside its own network
namespace, where the host's localhost registry is unreachable, so it shows FAILED.
EOF
