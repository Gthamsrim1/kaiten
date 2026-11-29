#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"
report footprint
N=${N:-10}

size_of() { stat -Lc %s "$@" 2>/dev/null | awk '{s+=$1} END {printf "%.1f", s/1048576}'; }

docker_bins=()
for b in docker dockerd containerd containerd-shim-runc-v2 runc docker-proxy docker-init ctr; do
	p=$(command -v "$b" 2>/dev/null) && docker_bins+=("$p")
done
for d in /usr/libexec/docker/cli-plugins /usr/lib/docker/cli-plugins; do
	[ -d "$d" ] && docker_bins+=("$d"/*)
done

echo "## Install size"
echo
echo "| | MB |"
echo "|---|---:|"
echo "| kaiten (one static binary) | $(size_of "$K") |"
have_docker && echo "| docker ($(basename -a "${docker_bins[@]}" | tr '\n' ' ')) | $(size_of "${docker_bins[@]}") |"
echo

echo "## Idle memory (no containers running)"
echo
cleanup_kaiten
echo "| | RSS MB |"
echo "|---|---:|"
echo "| kaiten | 0 (no daemon) |"
if have_docker; then
	daemons=$(pgrep -x 'dockerd|containerd' | tr '\n' ' ')
	echo "| docker (dockerd + containerd) | $(rss_mb $daemons) |"
fi
echo

k pull alpine >/dev/null 2>&1
have_docker && docker pull -q alpine >/dev/null 2>&1

k run -d --name fp1 --network none alpine sleep 600 >/dev/null
sleep 1
shim=$(kaiten_shims)
init=$("$K" inspect fp1 | python3 -c 'import json,sys; print(json.load(sys.stdin)[0]["State"]["Pid"])')
echo "## One idle container (alpine sleep)"
echo
echo "| | runtime RSS MB | runtime PSS MB | container process RSS MB |"
echo "|---|---:|---:|---:|"
echo "| kaiten (shim, includes the FUSE image server) | $(rss_mb $shim) | $(pss_mb $shim) | $(rss_mb "$init") |"
if have_docker; then
	before=$(rss_mb $daemons)
	docker run -d --name fp1 --network none alpine sleep 600 >/dev/null
	sleep 1
	dpid=$(docker inspect -f '{{.State.Pid}}' fp1)
	dshim=$(ps -o ppid= -p "$dpid" | tr -d ' ')
	after=$(rss_mb $daemons)
	echo "| docker (containerd-shim; daemons grew $(awk -v a="$after" -v b="$before" 'BEGIN{printf "%.1f", a-b}') MB) | $(rss_mb "$dshim") | n/a (root) | $(rss_mb "$dpid") |"
	docker rm -f fp1 >/dev/null
fi
k rm -f fp1 >/dev/null
echo

echo "## $N concurrent containers (alpine sleep)"
echo
echo "| | start all (ms) | runtime RSS MB total | per container MB | stop+remove all (ms) |"
echo "|---|---:|---:|---:|---:|"
s=$(now_ms)
for i in $(seq "$N"); do k run -d --name "fpn$i" --network none alpine sleep 600 >/dev/null; done
t_start=$(($(now_ms) - s))
sleep 1
shims=$(kaiten_shims | tr '\n' ' ')
total=$(pss_mb $shims)
s=$(now_ms)
"$K" rm -f $(for i in $(seq "$N"); do echo "fpn$i"; done) >/dev/null
t_rm=$(($(now_ms) - s))
echo "| kaiten (PSS of shims) | $t_start | $total | $(awk -v t="$total" -v n="$N" 'BEGIN{printf "%.1f", t/n}') | $t_rm |"

if have_docker; then
	base=$(rss_mb $daemons)
	s=$(now_ms)
	for i in $(seq "$N"); do docker run -d --name "fpn$i" --network none alpine sleep 600 >/dev/null; done
	t_start=$(($(now_ms) - s))
	sleep 1
	dshims=$(for i in $(seq "$N"); do ps -o ppid= -p "$(docker inspect -f '{{.State.Pid}}' "fpn$i")"; done | tr -d ' ' | tr '\n' ' ')
	grow=$(awk -v a="$(rss_mb $daemons)" -v b="$base" 'BEGIN{printf "%.1f", a-b}')
	total=$(awk -v a="$(rss_mb $dshims)" -v g="$grow" 'BEGIN{printf "%.1f", a+g}')
	s=$(now_ms)
	docker rm -f $(for i in $(seq "$N"); do echo "fpn$i"; done) >/dev/null
	t_rm=$(($(now_ms) - s))
	echo "| docker (RSS of shims + daemon growth, plus $(rss_mb $daemons) MB of daemons) | $t_start | $total | $(awk -v t="$total" -v n="$N" 'BEGIN{printf "%.1f", t/n}') | $t_rm |"
fi
