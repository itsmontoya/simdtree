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
