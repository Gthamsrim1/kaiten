#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"
report compose
P=$(mktemp -d "${TMPDIR:-/tmp}/kaiten-compose.XXXX")
cleanup() {
	(cd "$P" && "$K" down -v >/dev/null 2>&1)
	for e in "${ENGINES[@]}"; do (cd "$P" && $(compose_cmd "$e") down -v >/dev/null 2>&1); done
	rm -rf "$P"
	true
}
trap cleanup EXIT
SERVICES=${SERVICES:-5}
k pull python:3-alpine >/dev/null
for e in "${ENGINES[@]}"; do eng "$e" pull -q python:3-alpine >/dev/null; done

{
	echo "name: benchstack"
	echo "services:"
	for i in $(seq "$SERVICES"); do
		echo "  s$i:"
		echo "    image: python:3-alpine"
		echo "    command: python -m http.server $((8100 + i))"
		echo "    init: true"
		[ "$i" -gt 1 ] && echo "    after: [s$((i - 1))]"
	done
} >"$P/kaiten.yml"
{
	echo "name: benchstack"
	echo "services:"
	for i in $(seq "$SERVICES"); do
		echo "  s$i:"
		echo "    image: python:3-alpine"
		echo "    command: python -m http.server $((8100 + i))"
		echo "    init: true"
		[ "$i" -gt 1 ] && echo "    depends_on: [s$((i - 1))]"
	done
} >"$P/compose.yml"

kup() { (cd "$P" && "$K" up -d >/dev/null 2>&1); }
kdown() { (cd "$P" && "$K" down >/dev/null 2>&1); }
eup() { (cd "$P" && $(compose_cmd "$E") up -d >/dev/null 2>&1); }
edown() { (cd "$P" && $(compose_cmd "$E") down >/dev/null 2>&1); }

median_of() {
	local fn=$1 setup=$2 t=()
	for i in 1 2 3; do
		$setup
		t+=("$(ms_of "$fn")")
	done
	printf '%s\n' "${t[@]}" | median
}

network=pod
command -v pasta >/dev/null || network="host (pasta not installed)"
echo "## $SERVICES python services in a chain of \`after\`/\`depends_on\` (ms, median of 3)"
echo
echo "kaiten network: $network; other engines: their compose tool's default network"
echo "(docker compose for docker, podman-compose for podman)."
echo
header operation
up=("$(median_of kup kdown)") again=("$(median_of kup true)")
for E in "${ENGINES[@]}"; do
	up+=("$(median_of eup edown)")
	again+=("$(median_of eup true)")
	edown
done
cells "up -d (create + start all)" "${up[@]}"
cells "up -d again (nothing changed)" "${again[@]}"

kup
sleep 12
shims="$(kaiten_shims | tr '\n' ' ') $(cat "$KAITEN_ROOT/pods/benchstack.pasta.pid" 2>/dev/null)"
inits=$("$K" ps -q | while read -r id; do "$K" inspect "$id" | python3 -c 'import json,sys; print(json.load(sys.stdin)[0]["State"]["Pid"])'; done | tr '\n' ' ')
apps=$(tree_pids $inits)
mem=("$(rss_mb $shims) MB runtime + $(rss_mb $apps) MB containers")
downs=("$(ms_of kdown)")
for E in "${ENGINES[@]}"; do
	daemons=$(daemon_pids "$E")
	before=0
	[ -n "${daemons// /}" ] && before=$(rss_mb $daemons)
	eup
	sleep 12
	ids=$(cd "$P" && $(compose_cmd "$E") ps -q 2>/dev/null)
	einits=$(for id in $ids; do eng "$E" inspect -f '{{.State.Pid}}' "$id"; done | tr '\n' ' ')
	rts=$(for p in $einits; do ps -o ppid= -p "$p"; done | tr -d ' ' | tr '\n' ' ')
	grow=0
	[ -n "${daemons// /}" ] && grow=$(awk -v a="$(rss_mb $daemons)" -v b="$before" 'BEGIN{printf "%.1f", a-b}')
	mem+=("$(awk -v a="$(rss_mb $rts)" -v g="$grow" 'BEGIN{printf "%.1f", a+g}') MB runtime + $(rss_mb $(tree_pids $einits)) MB containers, plus $before MB of daemons")
	downs+=("$(ms_of edown)")
done
cells "memory of the running stack, settled (RSS)" "${mem[@]}"
cells "down" "${downs[@]}"
