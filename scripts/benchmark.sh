#!/bin/sh
set -eu

if [ "$#" -lt 1 ]; then
    printf '%s\n' 'usage: sh scripts/benchmark.sh OUTPUT_DIR [go test flags] [-args benchmark flags]' >&2
    exit 2
fi

output_dir=$1
shift
benchmark_package=${SIMDTREE_BENCH_PACKAGE:-./internal/bench}
mkdir -p "$output_dir"

if [ -e "$output_dir/bench.txt" ] || [ -e "$output_dir/environment.txt" ]; then
    printf 'benchmark output already exists in %s\n' "$output_dir" >&2
    exit 2
fi

{
    printf '%s\n' 'Command arguments (one per line)'
    printf '%s\n' go test "$benchmark_package" -run '^$' -bench '^BenchmarkSearch$' -benchmem "$@"
    printf '\n%s\n' 'Environment'
    uname -sr
    if command -v sw_vers >/dev/null 2>&1; then
        sw_vers
        for feature in hw.optional.neon hw.optional.avx2_0 hw.optional.avx512f hw.cachelinesize; do
            sysctl "$feature" 2>/dev/null || printf '%s: unavailable\n' "$feature"
        done
    elif [ -r /proc/cpuinfo ]; then
        awk -F: '/^(model name|flags|Features)[[:space:]]*:/ && !seen[$1]++ {print}' /proc/cpuinfo
    fi
    go version
    go env -json GOOS GOARCH GOARM64 GOAMD64 GOFLAGS GOEXPERIMENT CGO_ENABLED
    printf 'GOMAXPROCS=%s\n' "${GOMAXPROCS:-default}"
    printf 'GOMEMLIMIT=%s\n' "${GOMEMLIMIT:-default}"
    printf 'GODEBUG=%s\n' "${GODEBUG:-default}"
    git rev-parse HEAD
    if [ -n "$(git status --porcelain)" ]; then
        printf '%s\n' 'Worktree has local changes'
    fi
} > "$output_dir/environment.txt"

if go test "$benchmark_package" -run '^$' -bench '^BenchmarkSearch$' -benchmem "$@" > "$output_dir/bench.txt" 2>&1; then
    cat "$output_dir/bench.txt"
else
    cat "$output_dir/bench.txt" >&2
    exit 1
fi
