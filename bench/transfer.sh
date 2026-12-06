#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"
report transfer
W=$(mktemp -d "${TMPDIR:-/tmp}/kaiten-xfer.XXXX")
XFER_RUNS=${XFER_RUNS:-5}
cleanup() {
	rm -rf "$W"
	"$K" rm -f xreg xc >/dev/null 2>&1
	for e in "${ENGINES[@]}"; do
		eng "$e" rm -f xc >/dev/null 2>&1
		eng "$e" rmi "localhost/$IMG" >/dev/null 2>&1 || true
	done
	true
}
trap cleanup EXIT
IMG=${IMG:-python:3-alpine}
k pull "$IMG" >/dev/null
k pull registry:2 >/dev/null
for e in "${ENGINES[@]}"; do eng "$e" pull -q "$IMG" >/dev/null; done

pushflags() { [ "$1" = podman ] && echo "--tls-verify=false"; true; }

rt() {
	local r=$1
	shift
	if [ "$r" = kaiten ]; then "$K" "$@"; else eng "$r" "$@"; fi
}

med_of() {
	local setup=$1 t=() v i
	shift
	for i in $(seq "$XFER_RUNS"); do
		$setup >/dev/null 2>&1 || true
		v=$(ms_of "$@")
		if [ "$v" = FAILED ]; then
			echo FAILED
			return 0
		fi
		t+=("$v")
	done
	printf '%s\n' "${t[@]}" | median
}

fresh_container() {
	rt "$1" rm -f xc
	rt "$1" rmi xcommit:latest
	rt "$1" run --name xc --network none "$IMG" sh -c 'head -c 52428800 /dev/urandom > /data.bin'
}

fresh_registry() {
	"$K" rm -f xreg
	"$K" run -d --name xreg --network host registry:2
	for i in $(seq 50); do curl -sf localhost:5000/v2/ && break; sleep 0.2; done
}

RTS=(kaiten "${ENGINES[@]}")

echo "## $IMG (ms, median of $XFER_RUNS; sizes in MB)"
echo
header operation

out=()
for r in "${RTS[@]}"; do out+=("$(med_of "fresh_container $r" rt "$r" commit xc xcommit:latest)"); done
cells "commit (50 MB of changes)" "${out[@]}"

out=()
for r in "${RTS[@]}"; do out+=("$(med_of "rm -f $W/$r.tar" rt "$r" save -o "$W/$r.tar" "$IMG")"); done
cells "save" "${out[@]}"
out=()
for r in "${RTS[@]}"; do out+=("$(mb "$(stat -c %s "$W/$r.tar")")"); done
cells "archive size (MB)" "${out[@]}"

sync -f "$W"
out=()
for r in "${RTS[@]}"; do out+=("$(med_of true rt "$r" load -i "$W/$r.tar")"); done
cells "load (image already present)" "${out[@]}"
out=("")
for e in "${ENGINES[@]}"; do out+=("$(eng "$e" load -i "$W/kaiten.tar" >/dev/null 2>&1 && echo yes || echo NO)"); done
cells "loads the kaiten archive" "${out[@]}"

chunkflags() {
	case $1 in
	kaiten) echo "--compression zstd:chunked" ;;
	podman) echo "--tls-verify=false --compression-format zstd:chunked --force-compression" ;;
	esac
}

first=() again=() back=() chunked=()
for r in "${RTS[@]}"; do
	ref=localhost:5000/bench/$r:1
	rt "$r" tag "$IMG" "$ref"
	first+=("$(med_of fresh_registry rt "$r" push $(pushflags "$r") "$ref")")
	again+=("$(med_of true rt "$r" push $(pushflags "$r") "$ref")")
	if [ "$r" = kaiten ]; then
		back+=("$(med_of "rt kaiten rmi $ref" rt kaiten pull "$ref")")
	else
		back+=("")
	fi
	if [ -n "$(chunkflags "$r")" ]; then
		chunked+=("$(med_of fresh_registry rt "$r" push $(chunkflags "$r") "$ref")")
	else
		chunked+=("")
	fi
done
cells "push to an empty local registry" "${first[@]}"
cells "push again (layers exist)" "${again[@]}"
cells "push as zstd:chunked to an empty registry" "${chunked[@]}"
cells "pull back from local registry (chunks already stored)" "${back[@]}"
echo
echo "docker-rootless runs its daemon in its own network namespace, where"
echo "localhost:5000 is not the host's registry, so its push rows can show FAILED."

"$K" rmi xcommit:latest localhost:5000/bench/kaiten:1 >/dev/null 2>&1 || true
for e in "${ENGINES[@]}"; do eng "$e" rmi xcommit:latest "localhost:5000/bench/$e:1" >/dev/null 2>&1; done
true
