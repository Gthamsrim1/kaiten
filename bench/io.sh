#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"
report io
RUNS=${IO_RUNS:-5}
cleanup_kaiten
k pull node:22-alpine >/dev/null
k pull python:3-alpine >/dev/null
have_docker && docker pull -q node:22-alpine >/dev/null && docker pull -q python:3-alpine >/dev/null

fresh() {
	echo "$1 rm -f io; $1 run -d --name io --network none $2 sleep 600"
}

measure() {
	local label=$1 img=$2 mode=$3 cmd=$4 a b
	local kp dp id
	id=$(echo "$label" | tr -c 'a-zA-Z0-9' _)
	kp=$(fresh "$K" "$img")
	dp=$(fresh docker "$img")
	if [ "$mode" = warm ]; then
		bash -c "$kp" >/dev/null 2>&1
		"$K" exec io sh -c "$cmd" >/dev/null 2>&1
		a=$(hf "io_k_$id" --warmup 1 "$K exec io sh -c '$cmd'")
	else
		a=$(hf "io_k_$id" --prepare "bash -c '$kp' " "$K exec io sh -c '$cmd'")
	fi
	b=n/a
	if have_docker; then
		if [ "$mode" = warm ]; then
			bash -c "$dp" >/dev/null 2>&1
			docker exec io sh -c "$cmd" >/dev/null 2>&1
			b=$(hf "io_d_$id" --warmup 1 "docker exec io sh -c '$cmd'")
		else
			b=$(hf "io_d_$id" --prepare "bash -c '$dp' " "docker exec io sh -c '$cmd'")
		fi
	fi
	echo "| $label | $a | $b |"
}

echo "## Inside a container (ms, mean ± stddev of $RUNS)"
echo
echo "| operation | kaiten | docker |"
echo "|---|---:|---:|"
measure "exec baseline (true)" alpine warm "true"
measure "read 124 MB binary, first time" node:22-alpine cold "cat /usr/local/bin/node >/dev/null"
measure "read 124 MB binary, again" node:22-alpine warm "cat /usr/local/bin/node >/dev/null"
measure "node -e 0, first in container" node:22-alpine cold "node -e 0"
measure "python imports (json asyncio http email sqlite3), first" python:3-alpine cold "python -c \"import json, asyncio, http.server, email.mime.text, sqlite3\""
measure "python imports, again" python:3-alpine warm "python -c \"import json, asyncio, http.server, email.mime.text, sqlite3\""
measure "find / (metadata walk), first" python:3-alpine cold "find / -xdev >/dev/null"
measure "find / (metadata walk), again" python:3-alpine warm "find / -xdev >/dev/null"
measure "ls -lR /usr (stat every file)" python:3-alpine warm "ls -lR /usr >/dev/null"
measure "write 256 MB + fsync (overlay upper)" alpine warm "dd if=/dev/zero of=/root/f bs=1M count=256 conv=fsync 2>/dev/null; rm /root/f"
measure "create + delete 2000 small files" alpine warm "mkdir -p /root/s && cd /root/s && for i in \$(seq 2000); do echo x > f\$i; done && cd / && rm -rf /root/s"
measure "copy-up: append 1 byte to 124 MB file" node:22-alpine cold "echo >> /usr/local/bin/node"

"$K" rm -f io >/dev/null 2>&1 || true
have_docker && docker rm -f io >/dev/null 2>&1
true
