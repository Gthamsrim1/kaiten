#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"
report footprint
N=${N:-10}
SETTLE=${SETTLE:-12}

size_of() { stat -Lc %s "$@" 2>/dev/null | awk '{s+=$1} END {printf "%.1f", s/1048576}'; }

engine_bins() {
	local names=() b p d
	case $1 in
	docker) names=(docker dockerd containerd containerd-shim-runc-v2 runc docker-proxy docker-init ctr) ;;
	docker-rootless) names=(docker dockerd containerd containerd-shim-runc-v2 runc docker-proxy docker-init ctr rootlesskit slirp4netns) ;;
	podman) names=(podman conmon crun runc catatonit) ;;
	esac
	for b in "${names[@]}"; do
		p=$(command -v "$b" 2>/dev/null) && echo "$p"
	done
	case $1 in
	docker*) for d in /usr/libexec/docker/cli-plugins /usr/lib/docker/cli-plugins; do [ -d "$d" ] && ls -d "$d"/*; done ;;
	podman) for d in /usr/lib/podman /usr/libexec/podman; do [ -d "$d" ] && ls -d "$d"/*; done ;;
	esac
	[ "$1" = docker-rootless ] && ls /usr/share/docker.io/contrib/dockerd-rootless.sh 2>/dev/null
	true
}

echo "## Install size"
echo
echo "| | MB |"
echo "|---|---:|"
echo "| kaiten (one binary) | $(size_of "$K") |"
for e in "${ENGINES[@]}"; do
	mapfile -t bins < <(engine_bins "$e")
	echo "| $e ($(basename -a "${bins[@]}" | tr '\n' ' ')) | $(size_of "${bins[@]}") |"
done
echo

echo "## Idle memory (no containers running)"
echo
cleanup_kaiten
cleanup_engines fp1 $(seq -f 'fpn%g' "$N")
declare -A daemons
echo "| | RSS MB | processes |"
echo "|---|---:|---|"
echo "| kaiten | 0 | none |"
for e in "${ENGINES[@]}"; do
	daemons[$e]=$(daemon_pids "$e")
	if [ -n "${daemons[$e]// /}" ]; then
		echo "| $e | $(rss_mb ${daemons[$e]}) | $(ps -o comm= -p "$(echo ${daemons[$e]} | tr ' ' ',')" | sort | uniq -c | awk '{printf "%s%s", (NR>1?", ":""), ($1>1? $2" ×"$1 : $2)}') |"
	else
		echo "| $e | 0 | none |"
	fi
done
echo

k pull alpine >/dev/null 2>&1
for e in "${ENGINES[@]}"; do eng "$e" pull -q alpine >/dev/null 2>&1; done

daemon_mb() { [ -n "${daemons[$1]// /}" ] && rss_mb ${daemons[$1]} || echo 0; }
rmnow() { [ "$1" = podman ] && echo "-t 0"; true; }
sub() { awk -v a="$1" -v b="$2" 'BEGIN{printf "%.1f", a-b}'; }

k run -d --name fp1 --network none alpine sleep 600 >/dev/null
sleep "$SETTLE"
shim=$(kaiten_shims)
init=$("$K" inspect fp1 | python3 -c 'import json,sys; print(json.load(sys.stdin)[0]["State"]["Pid"])')
echo "## One idle container (alpine sleep, measured after ${SETTLE} s)"
echo
echo "| | runtime RSS MB | runtime PSS MB | container process RSS MB | daemons grew MB |"
echo "|---|---:|---:|---:|---:|"
echo "| kaiten (shim, includes the FUSE image server) | $(rss_mb $shim) | $(pss_mb $shim) | $(rss_mb "$init") | 0 |"
k rm -f fp1 >/dev/null
for e in "${ENGINES[@]}"; do
	before=$(daemon_mb "$e")
	eng "$e" run -d --name fp1 --network none alpine sleep 600 >/dev/null
	sleep "$SETTLE"
	pid=$(eng "$e" inspect -f '{{.State.Pid}}' fp1)
	rt=$(runtime_pid "$e" fp1)
	pss="n/a (root)"
	rootless "$e" && pss=$(pss_mb "$rt")
	echo "| $e ($(ps -o comm= -p "$rt")) | $(rss_mb "$rt") | $pss | $(rss_mb "$pid") | $(sub "$(daemon_mb "$e")" "$before") |"
	eng "$e" rm -f $(rmnow "$e") fp1 >/dev/null
done
echo

names() { for i in $(seq "$N"); do echo "fpn$i"; done; }
echo "## $N concurrent containers (alpine sleep, memory measured after ${SETTLE} s)"
echo
echo "| | start all (ms) | runtime MB total | per container MB | stop+remove all (ms) |"
echo "|---|---:|---:|---:|---:|"
s=$(now_ms)
for n in $(names); do k run -d --name "$n" --network none alpine sleep 600 >/dev/null; done
t_start=$(($(now_ms) - s))
sleep "$SETTLE"
total=$(pss_mb $(kaiten_shims | tr '\n' ' '))
s=$(now_ms)
"$K" rm -f $(names) >/dev/null
t_rm=$(($(now_ms) - s))
echo "| kaiten (PSS of shims) | $t_start | $total | $(awk -v t="$total" -v n="$N" 'BEGIN{printf "%.1f", t/n}') | $t_rm |"

for e in "${ENGINES[@]}"; do
	base=$(daemon_mb "$e")
	s=$(now_ms)
	for n in $(names); do eng "$e" run -d --name "$n" --network none alpine sleep 600 >/dev/null; done
	t_start=$(($(now_ms) - s))
	sleep "$SETTLE"
	rts=$(for n in $(names); do runtime_pid "$e" "$n"; done | tr '\n' ' ')
	total=$(awk -v a="$(mem_mb "$e" $rts)" -v g="$(sub "$(daemon_mb "$e")" "$base")" 'BEGIN{printf "%.1f", a+g}')
	s=$(now_ms)
	eng "$e" rm -f $(rmnow "$e") $(names) >/dev/null
	t_rm=$(($(now_ms) - s))
	kind="RSS"
	rootless "$e" && kind="PSS"
	echo "| $e ($kind of runtime processes + daemon growth, plus $(daemon_mb "$e") MB of daemons) | $t_start | $total | $(awk -v t="$total" -v n="$N" 'BEGIN{printf "%.1f", t/n}') | $t_rm |"
done
true
