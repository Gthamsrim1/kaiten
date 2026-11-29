#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"
report lifecycle
cleanup_kaiten
for img in alpine python:3-alpine node:22-alpine; do
	k pull "$img" >/dev/null
	have_docker && docker pull -q "$img" >/dev/null
done

row() {
	echo "| $1 | $2 | ${3:-n/a} |"
}
both() {
	if have_docker; then
		hf "$1" --warmup 2 "$2" "$3" | paste -sd' '
	else
		hf "$1" --warmup 2 "$2"
	fi
}

echo "## Latency (ms, mean ± stddev of $RUNS runs, --network none)"
echo
echo "| operation | kaiten | docker |"
echo "|---|---:|---:|"
for spec in \
	"run_true|run --rm --network none alpine true" \
	"run_echo_init|run --rm --network none --init alpine echo hi" \
	"run_python|run --rm --network none python:3-alpine python -c pass" \
	"run_node|run --rm --network none node:22-alpine node -e 0"; do
	name=${spec%%|*}
	args=${spec#*|}
	read -r a b <<<"$(both "$name" "$K $args" "docker $args" | sed 's/ ± /±/g')"
	row "\`$args\`" "${a/±/ ± }" "${b/±/ ± }"
done

for rt in kaiten docker; do
	[ "$rt" = docker ] && ! have_docker && continue
	bin=$K
	[ "$rt" = docker ] && bin=docker
	c=() s=() r=()
	for i in $(seq "$RUNS"); do
		t=$(now_ms); "$bin" create --name lc --network none alpine true >/dev/null 2>&1; c+=($(($(now_ms) - t)))
		t=$(now_ms); "$bin" start -a lc >/dev/null 2>&1; s+=($(($(now_ms) - t)))
		t=$(now_ms); "$bin" rm lc >/dev/null 2>&1; r+=($(($(now_ms) - t)))
	done
	declare "create_$rt=$(printf '%s\n' "${c[@]}" | median)"
	declare "start_$rt=$(printf '%s\n' "${s[@]}" | median)"
	declare "rm_$rt=$(printf '%s\n' "${r[@]}" | median)"
done
row "\`create\` (median)" "$create_kaiten" "${create_docker:-}"
row "\`start -a\` of \`true\` (median)" "$start_kaiten" "${start_docker:-}"
row "\`rm\` (median)" "$rm_kaiten" "${rm_docker:-}"

k run -d --name lcx --network none --init alpine sleep 600 >/dev/null
have_docker && docker run -d --name lcx --network none --init alpine sleep 600 >/dev/null
for spec in "exec|exec lcx true" "ps|ps -a" "inspect|inspect lcx" "logs|logs lcx" "images|images"; do
	name=${spec%%|*}
	args=${spec#*|}
	read -r a b <<<"$(both "cli_$name" "$K $args" "docker $args" | sed 's/ ± /±/g')"
	row "\`$args\`" "${a/±/ ± }" "${b/±/ ± }"
done

st=() sd=()
for i in $(seq 5); do
	t=$(now_ms); "$K" stop lcx >/dev/null; st+=($(($(now_ms) - t)))
	"$K" start lcx >/dev/null 2>&1
	if have_docker; then
		t=$(now_ms); docker stop lcx >/dev/null; sd+=($(($(now_ms) - t)))
		docker start lcx >/dev/null
	fi
done
row "\`stop\` (--init, median of 5)" "$(printf '%s\n' "${st[@]}" | median)" "$( [ ${#sd[@]} -gt 0 ] && printf '%s\n' "${sd[@]}" | median)"

pt=() pd=()
for i in $(seq 5); do
	t=$(now_ms); "$K" pause lcx >/dev/null; "$K" unpause lcx >/dev/null; pt+=($(($(now_ms) - t)))
	if have_docker; then
		t=$(now_ms); docker pause lcx >/dev/null; docker unpause lcx >/dev/null; pd+=($(($(now_ms) - t)))
	fi
done
row "\`pause\` + \`unpause\` (median of 5)" "$(printf '%s\n' "${pt[@]}" | median)" "$( [ ${#pd[@]} -gt 0 ] && printf '%s\n' "${pd[@]}" | median)"

"$K" rm -f lcx >/dev/null
have_docker && docker rm -f lcx >/dev/null
true
