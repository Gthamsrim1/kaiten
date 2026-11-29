#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"
report compose
P=$(mktemp -d "${TMPDIR:-/tmp}/kaiten-compose.XXXX")
trap '(cd "$P" && "$K" down -v >/dev/null 2>&1; docker compose down -v >/dev/null 2>&1); rm -rf "$P"' EXIT
SERVICES=${SERVICES:-5}
k pull python:3-alpine >/dev/null
have_docker && docker pull -q python:3-alpine >/dev/null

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
dup() { (cd "$P" && docker compose up -d >/dev/null 2>&1); }
ddown() { (cd "$P" && docker compose down >/dev/null 2>&1); }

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
echo "kaiten network: $network; docker: default bridge network."
echo
echo "| operation | kaiten | docker compose |"
echo "|---|---:|---:|"
a=$(median_of kup kdown)
b=n/a
have_docker && b=$(median_of dup ddown)
echo "| up -d (create + start all) | $a | $b |"
a=$(median_of kup true)
b=n/a
have_docker && b=$(median_of dup true)
echo "| up -d again (nothing changed) | $a | $b |"

kup
sleep 12
shims="$(kaiten_shims | tr '\n' ' ') $(cat "$KAITEN_ROOT/pods/benchstack.pasta.pid" 2>/dev/null)"
inits=$("$K" ps -q | while read -r id; do "$K" inspect "$id" | python3 -c 'import json,sys; print(json.load(sys.stdin)[0]["State"]["Pid"])'; done | tr '\n' ' ')
apps=$(tree_pids $inits)
kmem="$(rss_mb $shims) MB runtime + $(rss_mb $apps) MB containers (PSS: $(pss_mb $shims) + $(pss_mb $apps))"
dmem=n/a
if have_docker; then
	daemons=$(pgrep -x 'dockerd|containerd' | tr '\n' ' ')
	before=$(rss_mb $daemons)
	dup
	sleep 12
	dinits=$(cd "$P" && docker compose ps -q | xargs docker inspect -f '{{.State.Pid}}' | tr '\n' ' ')
	dshims=$(for p in $dinits; do ps -o ppid= -p "$p"; done | tr -d ' ' | tr '\n' ' ')
	dmem="$(awk -v a="$(rss_mb $dshims)" -v g="$(rss_mb $daemons)" -v b="$before" 'BEGIN{printf "%.1f", a+g-b}') MB runtime + $(rss_mb $(tree_pids $dinits)) MB containers, plus $before MB of daemons"
fi
echo "| memory of the running stack, settled (RSS) | $kmem | $dmem |"

a=$(ms_of kdown)
b=n/a
have_docker && b=$(ms_of ddown)
echo "| down | $a | $b |"
