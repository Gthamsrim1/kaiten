#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"
report transfer
W=$(mktemp -d "${TMPDIR:-/tmp}/kaiten-xfer.XXXX")
cleanup() {
	rm -rf "$W"
	"$K" rm -f xreg xc >/dev/null 2>&1
	for e in "${ENGINES[@]}"; do eng "$e" rm -f xc >/dev/null 2>&1; done
	true
}
trap cleanup EXIT
IMG=${IMG:-python:3-alpine}
k pull "$IMG" >/dev/null
k pull registry:2 >/dev/null
for e in "${ENGINES[@]}"; do eng "$e" pull -q "$IMG" >/dev/null; done

pushflags() { [ "$1" = podman ] && echo "--tls-verify=false"; true; }

echo "## $IMG (ms, one run each; sizes in MB)"
echo
header operation

k run --name xc --network none "$IMG" sh -c 'head -c 52428800 /dev/urandom > /data.bin' >/dev/null
out=("$(ms_of "$K" commit xc xcommit:latest)")
for e in "${ENGINES[@]}"; do
	eng "$e" run --name xc --network none "$IMG" sh -c 'head -c 52428800 /dev/urandom > /data.bin'
	out+=("$(ms_of eng "$e" commit xc xcommit:latest)")
done
cells "commit (50 MB of changes)" "${out[@]}"

out=("$(ms_of "$K" save -o "$W/kaiten.tar" "$IMG")")
for e in "${ENGINES[@]}"; do out+=("$(ms_of eng "$e" save -o "$W/$e.tar" "$IMG")"); done
cells "save" "${out[@]}"
out=()
for rt in kaiten "${ENGINES[@]}"; do out+=("$(mb "$(stat -c %s "$W/$rt.tar")")"); done
cells "archive size (MB)" "${out[@]}"

out=("$(ms_of "$K" load -i "$W/kaiten.tar")")
for e in "${ENGINES[@]}"; do out+=("$(ms_of eng "$e" load -i "$W/$e.tar")"); done
cells "load (image already present)" "${out[@]}"
out=("")
for e in "${ENGINES[@]}"; do out+=("$(eng "$e" load -i "$W/kaiten.tar" >/dev/null 2>&1 && echo yes || echo NO)"); done
cells "loads the kaiten archive" "${out[@]}"

k run -d --name xreg --network host registry:2 >/dev/null
for i in $(seq 50); do curl -sf localhost:5000/v2/ >/dev/null && break; sleep 0.2; done
k tag "$IMG" localhost:5000/bench/kaiten:1
first=("$(ms_of "$K" push localhost:5000/bench/kaiten:1)")
again=("$(ms_of "$K" push localhost:5000/bench/kaiten:1)")
for e in "${ENGINES[@]}"; do
	eng "$e" tag "$IMG" "localhost:5000/bench/$e:1"
	first+=("$(ms_of eng "$e" push $(pushflags "$e") "localhost:5000/bench/$e:1")")
	again+=("$(ms_of eng "$e" push $(pushflags "$e") "localhost:5000/bench/$e:1")")
done
cells "push to local registry" "${first[@]}"
cells "push again (layers exist)" "${again[@]}"
"$K" rmi localhost:5000/bench/kaiten:1 >/dev/null
out=("$(ms_of "$K" pull localhost:5000/bench/kaiten:1)")
for e in "${ENGINES[@]}"; do out+=(""); done
cells "pull back from local registry (chunks already stored)" "${out[@]}"
echo
echo "docker-rootless runs its daemon in its own network namespace, where"
echo "localhost:5000 is not the host's registry, so its push rows can show FAILED."

"$K" rmi xcommit:latest localhost:5000/bench/kaiten:1 >/dev/null 2>&1 || true
for e in "${ENGINES[@]}"; do eng "$e" rmi xcommit:latest "localhost:5000/bench/$e:1" >/dev/null 2>&1; done
true
