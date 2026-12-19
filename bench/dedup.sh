#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"
report dedup
W=$(mktemp -d "${TMPDIR:-/tmp}/kaiten-dedup.XXXX")
trap 'rm -rf "$W"' EXIT
k pull alpine >/dev/null
for e in "${ENGINES[@]}"; do eng "$e" pull -q alpine >/dev/null; done
SIZE_MB=${SIZE_MB:-200}

mkdir -p "$W/v1" "$W/v2" "$W/v3"
cat >"$W/v1/Dockerfile" <<EOD
FROM alpine
RUN head -c $((SIZE_MB << 20)) /dev/urandom > /big
EOD
cp "$W/v1/Dockerfile" "$W/v2/Dockerfile"
echo 'RUN echo "one more line" >> /big' >>"$W/v2/Dockerfile"
cp "$W/v1/Dockerfile" "$W/v3/Dockerfile"
echo 'RUN dd if=/dev/zero of=/big bs=1 count=16 seek=1000000 conv=notrunc' >>"$W/v3/Dockerfile"

sub() { awk -v a="$1" -v b="$2" 'BEGIN{printf "%.1f", a-b}'; }

grow() {
	local v=$1 out=() b e
	b=$(dir_alloc_mb "$KAITEN_ROOT")
	"$K" build -t "dd:$v" "$W/$v" >/dev/null 2>&1
	out+=("$(sub "$(dir_alloc_mb "$KAITEN_ROOT")" "$b")")
	for e in "${ENGINES[@]}"; do
		b=$(images_mb "$e")
		eng "$e" build -q -t "dd:$v" "$W/$v" >/dev/null 2>&1
		out+=("$(sub "$(images_mb "$e")" "$b")")
	done
	echo "${out[@]}"
}

echo "## Changing a ${SIZE_MB} MB file (MB added on disk)"
echo
header change
cells "v1: create the file" $(grow v1)
cells "v2: append one line" $(grow v2)
cells "v3: overwrite 16 bytes in the middle" $(grow v3)
echo

echo "## Startup does not depend on image size (lazy loading)"
echo
header "\`run --rm IMAGE true\` (ms)"
for img in alpine dd:v2; do
	echo "| $img | $(hf_all "dedup_run_${img/:/_}" "run --rm --network none $img true" --warmup 2) |"
done

"$K" rmi dd:v1 dd:v2 dd:v3 >/dev/null 2>&1 || true
"$K" image prune -a -f >/dev/null 2>&1 || true
for e in "${ENGINES[@]}"; do eng "$e" rmi dd:v1 dd:v2 dd:v3 >/dev/null 2>&1; done
true
