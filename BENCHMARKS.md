# Benchmark protocol

POC-00 characterized the host and defined the workloads below. Performance results start with POC-01. The hardware preflight ran a signedness-sensitive NEON compare and reduction but timed no search operations.

## Development host

| Property | Observed value |
| --- | --- |
| System | MacBook Air, Mac15,13, Apple M3 |
| Cores and memory | 4 performance cores, 4 efficiency cores, 24 GB RAM |
| OS and architecture | macOS 26.5.2 (25F84), Darwin ARM64 |
| L1 data cache | 128 KiB per performance core, 64 KiB per efficiency core |
| L2 cache | 16 MiB performance level, 4 MiB efficiency level |
| Reported cache line and OS page size | 128 B and 16 KiB |
| Go | go1.27.2, `GOARM64=v8.0`, `CGO_ENABLED=1`, empty `GOFLAGS` and `GOEXPERIMENT` |
| C hardware probe compiler | Apple clang 15.0.0, `-O2` |
| Statistical tooling | `benchstat` from `golang.org/x/perf@v0.0.0-20240707193131-dc66afd55b77` |

Hardware identity came from `system_profiler SPHardwareDataType`, cache values and the NEON flag from `sysctl`, OS details from `sw_vers`, and the page size from `getconf PAGESIZE`. macOS reports a 128-byte line. The alignment sweep will test both 64 and 128 bytes. L3 or system-level cache capacity was unavailable through the host probe.

The native NEON probe used unsigned 32-bit lanes `[0, 1, 2^31, 2^32-1]` and query `2^32-2`; it returned the expected count of three. Disassembly contained `cmhi.4s` and `addv.4s`. A translated AMD64 CPUID probe exposed POPCNT and reported AVX, OSXSAVE, AVX2 and AVX512F clear. Use this machine for translated scalar smoke tests and cross-build checks. SIMD performance comparisons on AMD64 require a native runner with documented CPU features and OS vector-state support.

The command-line developer tools do not expose `xctrace` here. Hardware-counter data is unavailable in this preflight. Report timing separately from any subsequently collected PMU data, and derive neither miss counts nor retired instruction counts from latency. [Apple Instruments documentation](https://developer.apple.com/documentation/xcode/addressing-cpu-bottlenecks)

## Workloads

Use 1K, 10K, 100K, 1M, 10M and, when memory and runtime permit, 100M keys per type. At 100M keys, the raw key arrays alone occupy 400 MB for `uint32` and 800 MB for `uint64`. Run one layout per process for large datasets and check memory pressure before interpreting results. Choose the sizes immediately around cache capacities by the measured working-set size of each representation, including the query stream when it is significant. The nominal 128 KiB, 4 MiB, and 16 MiB thresholds correspond to 32,768, 1,048,576 and 4,194,304 raw `uint32` keys and half those counts for `uint64`; include the 64 KiB L1D threshold on this host.

- Generate sequential, uniform random, clustered, sparse, and highly skewed sorted unique keys. Record the key type, generator parameters, and seed. Include values on either side of the signed boundary in validation inputs.
- Generate uniform successful, uniform unsuccessful, mixed, sequential, hot-key, and Zipfian lookups. For dense consecutive data, interior misses are impossible. Report out-of-domain misses separately from gap misses on sparse or spaced sequential datasets.
- Keep the dataset bytes, query order, and hit ratio identical across all implementations in a comparison. Verify expected result keys and hit or miss classification against the standard-library binary search. Use a fixed seed for the principal run and a separate recorded seed when confirming a result.
- Compare a warm small working set with a random working set beyond the reported cache capacities. Record query-buffer size and warm-up policy. Large random workloads use a warmed index with dispersed accesses; any explicit eviction experiment has its own report.
- Measure short and long ordered scans with equivalent start and result-count semantics. Measure independent batches, interleaved batches, and read-only parallel workers separately from serial point lookup.

## Timing and memory accounting

Set up data, build the index, and verify query results outside timed lookup loops. Consume a result checksum so the result cannot be optimized away. Keep an inlined standard-library baseline and inspect the cost of wrappers. Run lookup measurements with `GOMAXPROCS=1` for the serial track and record the worker count and CPU settings for concurrent trials. Separate serial calls from dependency-chained calls if the CPU can overlap independent query iterations. Use a common dependency mechanism and measure its overhead for all variants.

Collect ns/op, lookups/s, B/op, and allocs/op. For batch calls use both batch time and normalized ns/query. For scans report ns/key and amortized setup cost. Sample p50, p95 and p99 on a separate serial workload with preallocated samples, record the sample count, and report the observed timer floor. Preserve clock-inclusive timings, especially when lookups approach that floor.

Time construction separately on freshly prepared sorted inputs and report allocation bytes and count. Record retained backing storage, headers, padding, alignment slack, and metadata. Include all data required for point lookup and ordered operations. Label structural byte estimates and track peak live construction memory separately with a scoped process or runtime measurements, where available. Record depth and occupancy by layout. The sorted-array index has one backing slice, and all extra buffers required by a candidate layout count toward that candidate.

Where a host grants PMU access, collect cycles, retired instructions, cache and TLB misses, branch mispredictions, and bandwidth where the counters support these measurements. Record the exact event names, multiplexing and privilege settings, and capture counters in a separate run if the profiler changes timing.

## Repetition and reporting

Keep raw benchmark output and a sanitized environment record with the command, benchmark selection, Go compiler and flags, architecture and CPU features, code revision, and any known power or thermal conditions. The laptop has heterogeneous cores; do not claim core affinity unless it was observed or enforced. Interleave independent process runs of engine variants where practical. Use at least ten samples per principal comparison, summarize with `benchstat`, and report the median, uncertainty and statistically inconclusive outcomes. Retain unsuccessful results alongside the best configurations. [benchstat documentation](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat)

The initial matrix is standard binary search, branch-minimized binary search, Eytzinger, prefetched Eytzinger, homogeneous scalar and SIMD multiway, heterogeneous SIMD, and recursively blocked SIMD. Each stage adds one controlled comparison before expanding the matrix. The final review answers the brief using native-host results and records any gaps in the evidence.

## POC-01 harness

The suite lives in `internal/bench`. Go 1.24 or later is required. Pass Go benchmark flags before `-args` and fixture selections after it. This command records unmodified Go benchmark output and a separate environment file with no host name or machine identifier.

```sh
GOMAXPROCS=1 sh scripts/benchmark.sh /tmp/simdtree-poc01 \
  -count=10 -benchtime=30ms -args -sizes=1000 -modes=point \
  -patterns=hit,miss,mixed -distributions=uniform
benchstat /tmp/simdtree-poc01/bench.txt
```

- `-sizes` accepts comma-separated key counts. Both widths run for each count. The default is 1,000. Select 100M and other expensive cases explicitly and write each run to a fresh directory.
- `-distributions` accepts `sequential,uniform,clustered,sparse,skewed`. Sequential keys begin at zero. Uniform keys are independent full-width draws with duplicates discarded. The clustered generator spreads up to 16 narrow clusters across the domain. Sparse keys have fixed spacing across the domain. The skewed generator puts 90% of keys in approximately 1/32 of the domain at the standard sizes.
- `-patterns` accepts `hit,miss,outside,mixed,sequential,hot,zipf`. Misses are uniform over missing values in the interior when gaps exist. For a dense domain the generator uses exterior misses and labels their kind in the result. The `outside` pattern forces exterior misses. Mixed traces contain equal hit and miss counts at even trace lengths. Hot traces put 90% of selections on a small, seeded set. Zipfian traces use exponent 1.2. Sequential traces start at the minimum and wrap at the last key.
- `-queries` is a power-of-two trace length. The 4,096 default is for smoke runs. For principal large-working-set trials use a longer trace such as 131,072 and check that the visited index pages exceed the target cache capacity. Increase the trace to cover the full data set when measuring a global sequential sweep. Report query bytes and the chosen trace length alongside retained index bytes.
- `-modes` accepts `point,chained,latency,batch,parallel,scan-short,scan-long,build`. Point lookups share an interface dispatch through the benchmark adapters. The `stdlib-direct` point control calls `slices.BinarySearch` from the benchmark loop. Chained lookups decode each query with the preceding lookup result. Batch sizes and worker counts are set with `-batch` and `-workers`. Scan lengths are 16 and 1,024 keys, truncated to the data set size.
- `-seed` controls data and query generation. The default is 20261212. Datasets, oracle results, and validation happen outside timed lookup loops. The oracle compares lower-bound results against `slices.BinarySearch`. The build mode measures one owned index per operation. Its B/op measures total allocation per build. Retained bytes are structural estimates and exclude allocator size-class rounding.

Point and chained lookup publish ns/op and lookups/s. Batch publishes ns/op per batch, ns/query, and lookups/s. Parallel distributes deterministic query ordinals across fixed workers and reports aggregate throughput. Scan ns/key includes lower-bound startup. Latency mode reports the p50, p95, and p99 of the latest 16,384 or fewer clock-inclusive samples and a separately measured median clock floor. To force a fixed sample count use `-benchtime=16384x -args -modes=latency`. The order and checksum work are shared between implementations within each mode. Use `benchstat -col /impl` to compare variants in the same file once they are available.

### POC-01 smoke results

The [workload run](benchmarks/poc-01/workloads/bench.txt) exercised 70 cases across two key widths, five distributions, and seven query patterns. The [mode run](benchmarks/poc-01/modes/bench.txt) exercised all eight measurement modes for both widths. On the 1K-key fixture, the sorted adapter retained 4,024 bytes for `uint32` and 8,024 bytes for `uint64`. The lookup modes reported zero B/op and allocations/op. The two latency samples used 1,024 operations apiece and reported a 41 ns median timer floor. The mode run used four read workers with `GOMAXPROCS=1` to exercise the parallel harness.

The [ten-repeat point run](benchmarks/poc-01/repeated/bench.txt) produced medians from 12.30 to 13.13 ns/op on this one small uniform fixture, with confidence intervals from ±5% to ±61%. These are harness smoke measurements on the standard-library adapter. The [benchstat output](benchmarks/poc-01/repeated/benchstat.txt) and the environment files retain the variability and invocation details for reproduction.

## POC-02 binary search controls

Both baselines copy the same sorted input and return the least key at or above the query. The branch-minimized loop uses the borrow from unsigned subtraction to advance the interval base by either zero or half the remaining width. The possible rank stays between the base and the end of the remaining interval, inclusive. When one stored key remains, one final comparison selects its rank or the following rank. The ARM64 compiler emits `SUBS`, `NGC`, `AND`, and `ADD` to move the base for both widths. Loop, bounds, and result checks still branch. The `stdlib-direct` point loop eliminates adapter dispatch and calls the same compiled `slices.BinarySearch` function. [ARM64 compiler excerpts](benchmarks/poc-02/arm64-assembly.txt)

Both adapters retained one copied key slice and its header. All measured point and chained variants reported zero B/op and zero allocs/op. The following are Apple M3 medians in ns per lookup, measured using Go 1.27.2, `GOMAXPROCS=1`, ten repetitions, and a target duration of 20 ms per sample.

| Mixed point workload | Keys | Width | Standard library | Direct standard library | Branch-minimized |
| --- | ---: | --- | ---: | ---: | ---: |
| Uniform | 1,000 | 32 bit | 34.63 | 34.68 | 12.25 |
| Uniform | 1,000 | 64 bit | 35.91 | 34.38 | 11.97 |
| Uniform | 32,768 | 32 bit | 54.12 | 52.77 | 20.78 |
| Uniform | 32,768 | 64 bit | 66.78 | 65.50 | 34.92 |
| Sparse | 1,048,576 | 32 bit | 110.75 | 107.05 | 82.75 |
| Sparse | 1,048,576 | 64 bit | 125.4 | 120.6 | 112.3 |
| Sparse | 4,194,304 | 32 bit | 146.6 | 144.0 | 123.0 |
| Sparse | 4,194,304 | 64 bit | 283.2 | 276.9 | 247.8 |

On the uniform datasets, branch minimization reduced median time by 47–68% for random hits, interior misses, and mixed queries, and 4–38% for sequential queries. Its advantage narrowed for the larger sparse fixtures. At 4.2M `uint64` keys it reduced median time by 12.5% relative to the standard adapter. The differences at 4.2M `uint32` keys and 1M `uint64` keys were statistically inconclusive at the default benchstat threshold. Direct standard-library calls recorded up to 8% lower medians in the main point comparisons. [Uniform workloads](benchmarks/poc-02/workloads/benchstat.txt), [Cache sweep](benchmarks/poc-02/cache-sweep/benchstat.txt)

The dependency-chained measurements reverse the ranking at 4.2M sparse keys. Standard and branch-minimized medians were 134.6 and 185.2 ns for `uint32`, and 280.2 and 439.6 ns for `uint64`. Chaining the queries made the branch-minimized variant 38–57% slower than the standard variant at that size. At 1,000 keys the chained branch-minimized variant led by 14–19%. The workload, width, and dependency between calls materially affect the ranking. Both controls carry forward to tree comparisons. [Dependency-chained comparison](benchmarks/poc-02/chained/benchstat.txt)

At 1,000 keys, reducing the mixed uniform query trace from 32,768 to 4,096 dropped standard-library medians from 34.63 and 35.91 ns to 14.80 and 15.99 ns for `uint32` and `uint64`, respectively. Branch-minimized medians stayed near 12 ns. The short trace repeats query histories more often, which makes the comparison sensitive to trace length. Hardware counters were unavailable to identify the cause. [Short trace comparison](benchmarks/poc-02/short-trace/benchstat.txt)

Each comparison has adjacent raw output and an environment record. To reproduce the cache sweep and extract the lookup time comparison, run the following commands.

```sh
GOMAXPROCS=1 sh scripts/benchmark.sh /tmp/simdtree-poc02-cache \
  -count=10 -benchtime=20ms -args -sizes=1000,16384,32768,1048576,4194304 \
  -modes=point -distributions=sparse -patterns=mixed -queries=131072
benchstat -filter '.unit:ns/op' -col /impl -row '/key,/keys,/access' \
  -ignore .fullname /tmp/simdtree-poc02-cache/bench.txt
```

Use Go's slash-separated `-bench` matcher to build a single variant per process while preserving the fixture. This example selects the branch-minimized `uint64` case at the largest size above.

```sh
GOMAXPROCS=1 sh scripts/benchmark.sh /tmp/simdtree-poc02-branchless \
  -bench '^BenchmarkSearch$/^key=uint64$/^keys=4194304$/^dist=sparse$/^mode=point$/^access=mixed$/^impl=branchless$' \
  -count=10 -benchtime=20ms -args -sizes=4194304 -distributions=sparse -queries=131072
```
