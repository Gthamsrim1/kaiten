#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"
report lifecycle
cleanup_kaiten
cleanup_engines lc lcx
for img in alpine python:3-alpine node:22-alpine; do
	k pull "$img" >/dev/null
	for e in "${ENGINES[@]}"; do eng "$e" pull -q "$img" >/dev/null; done
done

echo "## Latency (ms, mean ± stddev of $RUNS runs, --network none)"
echo
header operation
for args in \
	"run --rm --network none alpine true" \
	"run --rm --network none --init alpine echo hi" \
	"run --rm --network none python:3-alpine python -c pass" \
	"run --rm --network none node:22-alpine node -e 0"; do
	echo "| \`$args\` | $(hf_all "run_$(echo "$args" | tr -c 'a-z0-9' _)" "$args" --warmup 2) |"
done

crud() {
	local c=() s=() r=() t
	for i in $(seq "$RUNS"); do
		t=$(now_ms); $1 create --name lc --network none alpine true >/dev/null 2>&1; c+=($(($(now_ms) - t)))
		t=$(now_ms); $1 start -a lc >/dev/null 2>&1; s+=($(($(now_ms) - t)))
		t=$(now_ms); $1 rm lc >/dev/null 2>&1; r+=($(($(now_ms) - t)))
	done
	echo "$(printf '%s\n' "${c[@]}" | median) $(printf '%s\n' "${s[@]}" | median) $(printf '%s\n' "${r[@]}" | median)"
}
declare -A cr st rm_
for rt in kaiten "${ENGINES[@]}"; do
	cmd=$K
	[ "$rt" = kaiten ] || cmd=$(ecmd "$rt")
	read -r "cr[$rt]" "st[$rt]" "rm_[$rt]" <<<"$(crud "$cmd")"
done
row_of() {
	local -n m=$2
	local out=() rt
	for rt in kaiten "${ENGINES[@]}"; do out+=("${m[$rt]}"); done
	cells "$1" "${out[@]}"
}
row_of "\`create\` (median)" cr
row_of "\`start -a\` of \`true\` (median)" st
row_of "\`rm\` (median)" rm_

k run -d --name lcx --network none --init alpine sleep 600 >/dev/null
for e in "${ENGINES[@]}"; do eng "$e" run -d --name lcx --network none --init alpine sleep 600 >/dev/null; done
for args in "exec lcx true" "ps -a" "inspect lcx" "logs lcx" "images"; do
	echo "| \`$args\` | $(hf_all "cli_${args%% *}" "$args" --warmup 2) |"
done

twostep() {
	local t=() s
	for i in $(seq 5); do
		s=$(now_ms); $1 "$2" lcx >/dev/null; t+=($(($(now_ms) - s)))
		$1 "$3" lcx >/dev/null 2>&1
		[ "${4:-}" = both ] && t[-1]=$(($(now_ms) - s))
	done
	printf '%s\n' "${t[@]}" | median
}
stops=() pauses=()
for rt in kaiten "${ENGINES[@]}"; do
	cmd=$K
	[ "$rt" = kaiten ] || cmd=$(ecmd "$rt")
	stops+=("$(twostep "$cmd" stop start)")
	pauses+=("$(twostep "$cmd" pause unpause both)")
done
cells "\`stop\` (--init, median of 5)" "${stops[@]}"
cells "\`pause\` + \`unpause\` (median of 5)" "${pauses[@]}"

"$K" rm -f lcx >/dev/null
for e in "${ENGINES[@]}"; do eng "$e" rm -f lcx >/dev/null; done
true
