#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"
report build
APP=$(mktemp -d "${TMPDIR:-/tmp}/kaiten-build.XXXX")
trap 'rm -rf "$APP"' EXIT
k pull python:3-alpine >/dev/null
for e in "${ENGINES[@]}"; do eng "$e" pull -q python:3-alpine >/dev/null; done

RUN=$(date +%s%N)
mkdir -p "$APP/src"
for i in $(seq 200); do printf 'def f%d():\n    return %d\n' "$i" "$i" >"$APP/src/mod$i.py"; done
head -c $((8 << 20)) /dev/urandom >"$APP/src/assets.bin"
echo 'print("hello")' >"$APP/app.py"
echo 'six==1.17.0' >"$APP/requirements.txt"
printf '__pycache__\n*.log\n' >"$APP/.dockerignore"
cat >"$APP/Dockerfile" <<EOF
FROM python:3-alpine
ENV BENCH_RUN=$RUN
WORKDIR /app
COPY requirements.txt ./
RUN pip install --no-cache-dir -r requirements.txt
COPY src/ ./src/
COPY app.py ./
CMD ["python", "app.py"]
EOF
cat >"$APP/kaiten.yml" <<EOF
name: bench
images:
  app:
    from: python:3-alpine
    env: {BENCH_RUN: "$RUN"}
    workdir: /app
    steps:
      - copy: requirements.txt ./
      - run: pip install -r requirements.txt
        cache: /root/.cache/pip
      - copy: src/ ./src/
      - copy: app.py ./
    cmd: [python, app.py]
EOF

kaiten_yml() { (cd "$APP" && "$K" build "$@" >/dev/null 2>&1); }
kaiten_df() { (cd "$APP" && "$K" build -t bench-df:latest "$@" . >/dev/null 2>&1); }
engine_df() {
	local e=$1
	shift
	(cd "$APP" && DOCKER_BUILDKIT=1 eng "$e" build -q -t bench-df:latest "$@" . >/dev/null 2>&1)
}

scenario() {
	local name=$1 setup=$2 out=() e
	eval "$setup"
	out+=("$(ms_of kaiten_yml ${NOCACHE:+--no-cache})")
	eval "$setup"
	out+=("$(ms_of kaiten_df ${NOCACHE:+--no-cache})")
	for e in "${ENGINES[@]}"; do
		eval "$setup"
		out+=("$(ms_of engine_df "$e" ${NOCACHE:+--no-cache})")
	done
	cells "$name" "${out[@]}"
}

echo "## Build time (ms, one run each, network-bound steps included)"
echo
h="| scenario | kaiten.yml | kaiten build (Dockerfile)" sep="|---|---:|---:"
for e in "${ENGINES[@]}"; do h+=" | $e build (Dockerfile)"; sep+="|---:"; done
echo "$h |"
echo "$sep|"
"$K" volume rm kaiten-cache-root-cache-pip >/dev/null 2>&1 || true
NOCACHE=1 scenario "cold (no build cache, empty pip cache)" "true"
scenario "rebuild, nothing changed" "true"
scenario "rebuild, app.py changed" 'echo "print(\"v2\")" > "$APP/app.py"'
scenario "rebuild, one of 200 sources changed" 'printf "def f7():\n    return 70\n" > "$APP/src/mod7.py"'
scenario "rebuild, dependency added (pip reruns)" 'printf "six==1.17.0\nidna==3.10\n" > "$APP/requirements.txt"'
echo
echo "kaiten.yml keeps pip's download cache in a cache volume across builds; the"
echo "Dockerfile variant installs with --no-cache-dir for every engine."
echo

echo "## Storage after the builds"
echo
echo "| | MB |"
echo "|---|---:|"
echo "| kaiten store (all images + build cache, allocated) | $(dir_alloc_mb "$KAITEN_ROOT") |"
for e in "${ENGINES[@]}"; do
	echo "| $e images (\`system df\`) | $(images_mb "$e") |"
	c=$(eng "$e" system df --format '{{.Type}} {{.Size}}' | awk '$1=="Build" {print $3}')
	[ -n "$c" ] && echo "| $e build cache (\`system df\`) | $c |"
done
true
