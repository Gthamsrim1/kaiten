#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"
report micro
echo '```'
(cd "$REPO" && go test -run '^$' -bench . -benchmem -benchtime "${BENCHTIME:-1s}" \
	./internal/chunk ./internal/cas ./internal/layer ./internal/content ./internal/tree ./internal/node 2>&1 |
	grep -E '^(Benchmark|ok|pkg:)')
echo '```'
