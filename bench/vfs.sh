#!/usr/bin/env bash
source "$(dirname "$0")/lib.sh"
report vfs
export ROOT=${ROOT:-$(mktemp -d "${TMPDIR:-/tmp}/kaiten-ds.XXXX")}
export FILES=${FILES:-300} SIZE_MB=${SIZE_MB:-1} KAITEN=$K
trap 'rm -rf "$ROOT"' EXIT
cd "$(mktemp -d "${TMPDIR:-/tmp}/kaiten-vfs.XXXX")"
bash "$BENCH_DIR/generate_dataset.sh" | tail -1 | sed 's/^/dataset: /'
echo
echo '```'
bash "$BENCH_DIR/benchmark_import.sh" 2>&1 | grep -E 'Benchmark|Time|objects|store'

bash "$BENCH_DIR/benchmark_dedup.sh"
bash "$BENCH_DIR/benchmark_startup.sh" 2>&1 | grep -E 'Benchmark|Time' 
echo '```'
