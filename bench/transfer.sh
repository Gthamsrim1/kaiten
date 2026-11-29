#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"
report transfer
W=$(mktemp -d "${TMPDIR:-/tmp}/kaiten-xfer.XXXX")
trap 'rm -rf "$W"; "$K" rm -f xreg xc >/dev/null 2>&1; docker rm -f xc >/dev/null 2>&1' EXIT
IMG=${IMG:-python:3-alpine}
k pull "$IMG" >/dev/null
k pull registry:2 >/dev/null
have_docker && docker pull -q "$IMG" >/dev/null

row() { echo "| $1 | $2 | ${3:-n/a} |"; }
echo "## $IMG (ms, one run each; sizes in MB)"
echo
echo "| operation | kaiten | docker |"
echo "|---|---:|---:|"

k run --name xc --network none "$IMG" sh -c 'head -c 52428800 /dev/urandom > /data.bin' >/dev/null
a=$(ms_of "$K" commit xc xcommit:latest)
b=""
if have_docker; then
	docker run --name xc --network none "$IMG" sh -c 'head -c 52428800 /dev/urandom > /data.bin'
	b=$(ms_of docker commit xc xcommit:latest)
fi
row "commit (50 MB of changes)" "$a" "$b"

a=$(ms_of "$K" save -o "$W/k.tar" "$IMG")
b=""
have_docker && b=$(ms_of docker save -o "$W/d.tar" "$IMG")
row "save" "$a" "$b"
row "archive size (MB)" "$(mb "$(stat -c %s "$W/k.tar")")" "$(have_docker && mb "$(stat -c %s "$W/d.tar")")"

a=$(ms_of "$K" load -i "$W/k.tar")
b=""
have_docker && b=$(ms_of docker load -i "$W/d.tar")
row "load (image already present)" "$a" "$b"
if have_docker; then
	row "docker load of the kaiten archive works" "" "$(docker load -i "$W/k.tar" >/dev/null 2>&1 && echo yes || echo NO)"
fi

k run -d --name xreg --network host registry:2 >/dev/null
for i in $(seq 50); do curl -sf localhost:5000/v2/ >/dev/null && break; sleep 0.2; done
k tag "$IMG" localhost:5000/bench/k:1
a=$(ms_of "$K" push localhost:5000/bench/k:1)
a2=$(ms_of "$K" push localhost:5000/bench/k:1)
b="" b2=""
if have_docker; then
	docker tag "$IMG" localhost:5000/bench/d:1
	b=$(ms_of docker push localhost:5000/bench/d:1)
	b2=$(ms_of docker push localhost:5000/bench/d:1)
fi
row "push to local registry" "$a" "$b"
row "push again (layers exist)" "$a2" "$b2"
"$K" rmi localhost:5000/bench/k:1 >/dev/null
a=$(ms_of "$K" pull localhost:5000/bench/k:1)
row "pull back from local registry (chunks already stored)" "$a" ""

"$K" rmi xcommit:latest localhost:5000/bench/k:1 >/dev/null 2>&1 || true
have_docker && docker rmi xcommit:latest localhost:5000/bench/d:1 >/dev/null 2>&1
true
