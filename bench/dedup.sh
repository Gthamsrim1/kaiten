#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"
report dedup
W=$(mktemp -d "${TMPDIR:-/tmp}/kaiten-dedup.XXXX")
trap 'rm -rf "$W"' EXIT
k pull alpine >/dev/null
have_docker && docker pull -q alpine >/dev/null
SIZE_MB=${SIZE_MB:-200}

mkdir -p "$W/v1" "$W/v2" "$W/v3"
cat >"$W/v1/Dockerfile" <<EOF
FROM alpine
RUN head -c $((SIZE_MB << 20)) /dev/urandom > /big
EOF
cp "$W/v1/Dockerfile" "$W/v2/Dockerfile"
echo 'RUN echo "one more line" >> /big' >>"$W/v2/Dockerfile"
cp "$W/v1/Dockerfile" "$W/v3/Dockerfile"
echo 'RUN dd if=/dev/zero of=/big bs=1 count=16 seek=1000000 conv=notrunc' >>"$W/v3/Dockerfile"

kaiten_mb() { dir_alloc_mb "$KAITEN_ROOT"; }

echo "## Changing a ${SIZE_MB} MB file (MB added on disk)"
echo
echo "| change | kaiten | docker |"
echo "|---|---:|---:|"
k0=$(kaiten_mb)
d0=$(have_docker && docker_images_mb || echo 0)
"$K" build -t dd:v1 "$W/v1" >/dev/null 2>&1
k1=$(kaiten_mb)
if have_docker; then docker build -q -t dd:v1 "$W/v1" >/dev/null; d1=$(docker_images_mb); fi
echo "| v1: create the file | $(awk -v a="$k1" -v b="$k0" 'BEGIN{printf "%.1f", a-b}') | $(have_docker && awk -v a="$d1" -v b="$d0" 'BEGIN{printf "%.1f", a-b}' || echo n/a) |"

for v in v2 v3; do
	label="v2: append one line"
	[ "$v" = v3 ] && label="v3: overwrite 16 bytes in the middle"
	kb=$(kaiten_mb)
	"$K" build -t "dd:$v" "$W/$v" >/dev/null 2>&1
	ka=$(kaiten_mb)
	dd_="n/a"
	if have_docker; then
		db=$(docker_images_mb)
		docker build -q -t "dd:$v" "$W/$v" >/dev/null
		dd_=$(awk -v a="$(docker_images_mb)" -v b="$db" 'BEGIN{printf "%.1f", a-b}')
	fi
	echo "| $label | $(awk -v a="$ka" -v b="$kb" 'BEGIN{printf "%.1f", a-b}') | $dd_ |"
done
echo

echo "## Startup does not depend on image size (lazy loading)"
echo
echo "| \`run --rm IMAGE true\` (ms) | kaiten | docker |"
echo "|---|---:|---:|"
for img in alpine dd:v2; do
	if have_docker; then
		read -r a b <<<"$(hf "dedup_run_${img/:/_}" --warmup 2 "$K run --rm --network none $img true" "docker run --rm --network none $img true" | paste -sd' ' | sed 's/ ± /±/g')"
	else
		a=$(hf "dedup_run_${img/:/_}" --warmup 2 "$K run --rm --network none $img true" | sed 's/ ± /±/g')
		b=n/a
	fi
	echo "| $img | ${a/±/ ± } | ${b/±/ ± } |"
done

"$K" rmi dd:v1 dd:v2 dd:v3 >/dev/null 2>&1 || true
"$K" image prune -a >/dev/null 2>&1 || true
have_docker && docker rmi dd:v1 dd:v2 dd:v3 >/dev/null 2>&1
true
