#!/usr/bin/env bash
set -uo pipefail
REPO=$(cd "$(dirname "$0")/../.." && pwd)
K=${KAITEN:-$REPO/kaiten}
export KAITEN_ROOT=${KAITEN_ROOT:-$HOME/.cache/kaiten-compat}
[ -x "$K" ] || (cd "$REPO" && go build -ldflags="-s -w" -o kaiten ./cmd/kaiten)

CHECKS=(
	"alpine%alpine%cmd%cat /etc/alpine-release%%^3\\."
	"busybox%busybox%cmd%busybox echo ok%%^ok"
	"hello-world%hello-world%cmd%%%Hello from Docker"
	"i386-alpine%i386/alpine%cmd%uname -m%%i686|x86_64"
	"ubuntu%ubuntu:24.04%cmd%sh -c '. /etc/os-release; echo \$ID; apt-get --version | head -1'%%ubuntu"
	"debian%debian:12-slim%cmd%dpkg --version%%Debian"
	"fedora%fedora:41%cmd%rpm --version%%RPM version"
	"python%python:3-alpine%cmd%python -c 'import ssl, sqlite3, json; print(ssl.OPENSSL_VERSION)'%%OpenSSL"
	"python-slim%python:3-slim%cmd%python -c 'import ctypes, ssl; print(42)'%%42"
	"node%node:22-alpine%cmd%node -e 'console.log(require(\"crypto\").randomBytes(4).length)'%%^4"
	"golang%golang:1.23-alpine%cmd%go version%%go1\\.23"
	"java%eclipse-temurin:21-jre-alpine%cmd%java -version%%version \"21"
	"ruby%ruby:alpine%cmd%ruby -e 'require \"json\"; puts JSON.generate([1])'%%\\[1\\]"
	"php%php:alpine%cmd%php -r 'echo json_encode([1]);'%%\\[1\\]"
	"perl%perl:slim%cmd%perl -e 'print 6*7'%%42"
	"bash%bash%cmd%bash -c 'echo \$((6*7))'%%42"
	"traefik%traefik:v3%cmd%traefik version%%Version"
	"prometheus%prom/prometheus%cmd%--version%%prometheus, version"
	"nginx%nginx:alpine%svc%%wget -qO- http://127.0.0.1/%Welcome to nginx"
	"httpd%httpd:alpine%svc%%wget -qO- http://127.0.0.1/%It works"
	"caddy%caddy:alpine%svc%%wget -qO- http://127.0.0.1/%Caddy"
	"redis%redis:alpine%svc%%redis-cli ping%PONG"
	"valkey%valkey/valkey:alpine%svc%%valkey-cli ping%PONG"
	"memcached%memcached:alpine%svc%%sh -c 'echo stats | nc -w1 127.0.0.1 11211'%STAT pid"
	"postgres%postgres:16-alpine%svc%-e POSTGRES_PASSWORD=x%pg_isready -h 127.0.0.1 -U postgres%accepting connections"
	"mariadb%mariadb:lts%svc%-e MARIADB_ROOT_PASSWORD=x%mariadb-admin -h127.0.0.1 -uroot -px ping%is alive"
	"mongo%mongo:7%svc%%mongosh --quiet --eval 'db.runCommand({ping:1}).ok'%^1"
	"rabbitmq%rabbitmq:alpine%svc%%sh -c 'netstat -tln | grep -q :5672 && rabbitmq-diagnostics -q ping'%Ping succeeded"
	"registry%registry:2%svc%%wget -qO- http://127.0.0.1:5000/v2/%\\{\\}"
	"nats%nats:alpine%svc%%wget -qO- http://127.0.0.1:8222/healthz%ok"
)

pass=0
fail=0
echo "| image | check | result | seconds |"
echo "|---|---|---|---:|"
for c in "${CHECKS[@]}"; do
	IFS='%' read -r name img mode args probe want <<<"$c"
	[ -n "${ONLY:-}" ] && [[ " $ONLY " != *" $name "* ]] && continue
	start=$(date +%s)
	out=$("$K" pull "$img" 2>&1)
	if [ $? -ne 0 ]; then
		result="pull failed: $(echo "$out" | tail -1)"
	elif [ "$mode" = cmd ]; then
		out=$(eval "\"$K\" run --rm --network none \"$img\" $args" 2>&1)
		result=$(echo "$out" | grep -Eq -- "$want" && echo ok || echo "FAILED: $(echo "$out" | tail -2 | tr '\n' ' ')")
	else
		"$K" rm -f "compat-$name" >/dev/null 2>&1
		eval "\"$K\" run -d --name \"compat-$name\" --network none $args \"$img\"" >/dev/null 2>&1
		result="FAILED: not ready in 90 s"
		for _ in $(seq 90); do
			if out=$(eval "\"$K\" exec \"compat-$name\" $probe" 2>&1) && echo "$out" | grep -Eq -- "$want"; then
				result=ok
				break
			fi
			sleep 1
		done
		[ "$result" = ok ] || result="$result; $("$K" logs "compat-$name" 2>&1 | tail -2 | tr '\n' ' ')"
		"$K" rm -f "compat-$name" >/dev/null 2>&1
	fi
	[ "$result" = ok ] && pass=$((pass + 1)) || fail=$((fail + 1))
	echo "| $img | ${mode/svc/service}${probe:+: \`$probe\`}${args:+ \`$args\`} | $result | $(($(date +%s) - start)) |"
done
echo
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]
