# SIMDTree KV benchmarks

POC-16 compares the public immutable index with a pre-sized Go map, sorted slices and an external B+ tree. The measurements below are medians of ten samples on Apple M3, Go 1.27.2, GOMAXPROCS=1. The [raw runs](benchmarks/poc-16) include exact command arguments, environment, benchmark output and benchstat summaries.

| Label | Implementation |
|---|---|
| split | SIMDTree with separate key and value arrays and 32 keys per node |
| sorted | Cloned key and value slices in sorted order with binary search |
| map | Go map with typed values and capacity for all entries |
| bplus | dmitrydikun/bptree v0.2.0, order 64 with boxed values |

## Method

Each fixture contains 262,144 keys of the form `4*i+2` and fixed arrays of 1 to 32 unsigned 64-bit words. Every word depends on the key and its position. Reads select 32,768 distinct ranks in a reproducible shuffled order. The mixed workload increments half the keys by one to generate misses. The hit workload queries only stored keys.

Each lookup sample builds a fresh index and validates all results against the input before timing. The loop performs independent queries by value and consumes the first and last words. These are warm averages per operation, including adapter calls. Each of the 960 exact lookup samples reported zero allocations.

Scans start at the same mixed queries, clamped near the end so 16 entries remain. Each operation seeks, then consumes 16 keys and the first and last words of each value through an iterator adapter. This path allocated once per scan for SIMDTree and sorted slices and three times for the B+ tree. The map lacks ordered traversal.

Build samples start with sorted inputs and measure one full build. SIMDTree checks input order and bulk loads, sorted slices assume valid input, and the map and B+ tree insert individually. The retained heap estimate subtracts live bytes before construction from live bytes afterwards. Both readings follow garbage collection and keep the input alive. The estimate includes the lookup adapter. B/op also includes temporary allocations.

## Results

The map had the lowest mixed lookup median for every tested combination. At 256-byte values with uint64 keys, sorted slices also beat SIMDTree on mixed lookups. SIMDTree used the same retained bytes per entry as sorted slices at the precision shown and had a lower median time for 16-entry scans at 8 and 64 bytes. These measurements cover one machine and fixture size. They do not measure persistent storage, updates or cold-cache behavior.

[Exact lookup statistics](benchmarks/poc-16/reads/benchstat.txt) · [Build and heap statistics](benchmarks/poc-16/build/benchstat.txt) · [Scan statistics](benchmarks/poc-16/scan/benchstat.txt)

### Mixed exact lookups in ns

| Key | Value bytes | split | sorted | map | bplus |
|---|---:|---:|---:|---:|---:|
| uint32 | 8 | 56.86 | 97.75 | 16.40 | 65.22 |
| uint32 | 16 | 58.44 | 98.08 | 22.18 | 64.18 |
| uint32 | 32 | 57.41 | 98.11 | 28.57 | 66.02 |
| uint32 | 64 | 60.81 | 90.72 | 34.58 | 70.38 |
| uint32 | 128 | 71.63 | 92.15 | 48.65 | 74.05 |
| uint32 | 256 | 91.63 | 102.80 | 90.72 | 127.65 |
| uint64 | 8 | 74.50 | 91.91 | 17.29 | 68.03 |
| uint64 | 16 | 72.31 | 105.25 | 22.98 | 71.54 |
| uint64 | 32 | 73.82 | 95.38 | 30.67 | 70.19 |
| uint64 | 64 | 76.46 | 92.95 | 39.28 | 75.90 |
| uint64 | 128 | 85.97 | 96.66 | 53.47 | 94.97 |
| uint64 | 256 | 117.25 | 106.80 | 90.97 | 130.60 |

### Successful exact lookups in ns

| Key | Value bytes | split | sorted | map | bplus |
|---|---:|---:|---:|---:|---:|
| uint32 | 8 | 52.66 | 95.87 | 7.85 | 70.16 |
| uint32 | 16 | 50.37 | 97.00 | 30.07 | 80.44 |
| uint32 | 32 | 50.77 | 96.79 | 42.85 | 81.51 |
| uint32 | 64 | 67.39 | 97.77 | 63.80 | 95.49 |
| uint32 | 128 | 87.23 | 92.31 | 93.66 | 134.85 |
| uint32 | 256 | 161.95 | 155.55 | 181.20 | 235.50 |
| uint64 | 8 | 64.63 | 90.63 | 7.71 | 78.80 |
| uint64 | 16 | 64.95 | 94.38 | 32.20 | 86.71 |
| uint64 | 32 | 64.89 | 93.48 | 48.49 | 99.47 |
| uint64 | 64 | 86.89 | 93.00 | 69.47 | 114.40 |
| uint64 | 128 | 96.93 | 109.85 | 97.19 | 148.20 |
| uint64 | 256 | 194.65 | 162.60 | 174.90 | 235.05 |

### Retained heap in bytes per entry

| Key | Value bytes | split | sorted | map | bplus |
|---|---:|---:|---:|---:|---:|
| uint32 | 8 | 12.00 | 12.00 | 36.08 | 55.86 |
| uint32 | 16 | 20.00 | 20.00 | 53.33 | 63.86 |
| uint32 | 32 | 36.00 | 36.00 | 96.08 | 79.86 |
| uint32 | 64 | 68.00 | 68.00 | 160.10 | 111.90 |
| uint32 | 128 | 132.00 | 132.00 | 288.10 | 175.90 |
| uint32 | 256 | 260.00 | 260.00 | 292.10 | 303.90 |
| uint64 | 8 | 16.00 | 16.00 | 36.08 | 64.12 |
| uint64 | 16 | 24.00 | 24.00 | 53.33 | 72.12 |
| uint64 | 32 | 40.00 | 40.00 | 96.08 | 88.12 |
| uint64 | 64 | 72.00 | 72.00 | 160.10 | 120.10 |
| uint64 | 128 | 136.00 | 136.00 | 288.10 | 184.10 |
| uint64 | 256 | 264.00 | 264.00 | 292.10 | 312.10 |

### Construction in milliseconds

| Key | Value bytes | split | sorted | map | bplus |
|---|---:|---:|---:|---:|---:|
| uint32 | 8 | 0.40 | 0.14 | 2.87 | 27.55 |
| uint32 | 16 | 0.28 | 0.17 | 2.43 | 28.69 |
| uint32 | 32 | 0.42 | 0.26 | 7.21 | 28.57 |
| uint32 | 64 | 0.82 | 0.44 | 7.97 | 29.93 |
| uint32 | 128 | 1.79 | 0.93 | 12.79 | 30.59 |
| uint32 | 256 | 3.90 | 1.87 | 12.02 | 30.51 |
| uint64 | 8 | 0.23 | 0.11 | 2.29 | 29.28 |
| uint64 | 16 | 0.28 | 0.15 | 2.35 | 29.43 |
| uint64 | 32 | 0.43 | 0.25 | 4.66 | 29.63 |
| uint64 | 64 | 0.86 | 0.44 | 8.06 | 29.69 |
| uint64 | 128 | 1.83 | 0.98 | 13.35 | 31.14 |
| uint64 | 256 | 4.10 | 2.03 | 12.63 | 31.76 |

### Ordered scans of 16 entries in ns

| Key | Value bytes | split | sorted | bplus |
|---|---:|---:|---:|---:|
| uint32 | 8 | 95.04 | 132.05 | 225.60 |
| uint32 | 64 | 196.75 | 233.70 | 368.15 |
| uint32 | 256 | 482.15 | 495.35 | 627.70 |
| uint64 | 8 | 116.55 | 135.40 | 230.95 |
| uint64 | 64 | 216.25 | 251.35 | 355.30 |
| uint64 | 256 | 488.15 | 492.25 | 655.45 |

## Reproduction

Run from the repository root with fresh output paths.

```sh
export GOMAXPROCS=1
sh scripts/benchmark.sh /tmp/kv-reads -bench '^BenchmarkKV$/./././^op=(hit|mixed)$' -count=10 -benchtime=32768x -timeout=30m
sh scripts/benchmark.sh /tmp/kv-build -bench '^BenchmarkKV$/./././^op=build$' -count=10 -benchtime=1x -timeout=30m
sh scripts/benchmark.sh /tmp/kv-scan -bench '^BenchmarkKVScan$' -count=10 -benchtime=32768x -timeout=30m
benchstat -filter '.unit:ns/op' -row /op,/key,/bytes -col /impl -ignore .fullname /tmp/kv-reads/bench.txt
benchstat -filter '.unit:(ns/op OR retained-B/key)' -row /key,/bytes -col /impl -ignore .fullname /tmp/kv-build/bench.txt
benchstat -filter '.unit:(ns/op OR allocs/op)' -row /key,/bytes -col /impl -ignore .fullname /tmp/kv-scan/bench.txt
```

Earlier results use different packages and workloads. See the [historical protocols](https://github.com/itsmontoya/simdtree/blob/bcde1f3d554de82f74171bb6b24b8a88aab65a34/BENCHMARKS.md) for those runs.
