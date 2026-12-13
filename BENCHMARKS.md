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

Hardware identity came from `system_profiler SPHardwareDataType`, cache values and the NEON flag from `sysctl`, OS details from `sw_vers`, and the page size from `getconf PAGESIZE`. macOS reports a 128-byte line. The alignment sweep tested both 64 and 128 bytes. L3 or system-level cache capacity was unavailable through the host probe.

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

The initial matrix comprises standard binary search, branch-minimized binary search, Eytzinger, prefetched Eytzinger, homogeneous scalar and SIMD multiway, heterogeneous SIMD, and recursively blocked SIMD. Each stage adds one controlled comparison before expanding the matrix. The final review answers the brief using native-host results and records any gaps in the evidence.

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

## POC-03 Eytzinger baselines

The heap uses one-based breadth-first indices and fills live slots from sorted input by an in-order walk. Search takes the left edge on equality. When the traversal exits the heap, shifting away trailing right edges plus the last left edge recovers the last lower-bound candidate. Index zero denotes an absent candidate. Ordered scans follow in-order successors in the same array.

All four Eytzinger variants own an identical 128-byte-aligned heap. The portable variant uses an unsigned subtraction borrow to choose the next child. The ARM64 variants use the same unsigned comparison and candidate recovery, with one assembly call per lookup. The no-hint path controls for the assembly traversal and call overhead. The two hint paths use a 64- or 128-byte descendant group, corresponding to four or five levels ahead for `uint32` and three or four levels ahead for `uint64`. A hint address is formed only when shifting the current node left by the prefetch distance stays within the live heap. Native tests verify the allocation address. The linked binary contains the expected `prfm pldl1keep` instructions. [ARM64 disassembly](benchmarks/poc-03/arm64-disassembly.txt)

On Apple M3, the main comparison used Go 1.27.2, `GOMAXPROCS=1`, a 131,072-query mixed hit/gap-miss trace, and ten 20 ms samples per case. Medians below are dependency-chained ns/query on sparse keys.

| Keys | Width | Standard library | Branch-minimized | Go Eytzinger | ARM64 no hint | 64 B hint | 128 B hint |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 1,000 | 32 bit | 36.34 | 31.41 | 22.55 | 26.95 | 27.55 | 27.54 |
| 1,000 | 64 bit | 35.82 | 30.12 | 20.96 | 25.61 | 26.06 | 26.02 |
| 4,194,304 | 32 bit | 132.60 | 168.65 | 105.75 | 114.00 | 60.42 | 77.80 |
| 4,194,304 | 64 bit | 287.4 | 449.0 | 225.4 | 219.7 | 116.1 | 131.2 |
| 10,000,000 | 32 bit | 209.1 | 281.6 | 245.3 | 263.8 | 129.5 | 147.1 |
| 10,000,000 | 64 bit | 274.1 | 353.4 | 392.4 | 403.9 | 165.3 | 171.3 |

At 1,000 keys, the Go heap led both the point loop and the chained track. The 64 B hint increased median point time by 16–22% relative to the unhinted ARM64 path. At 4.2M and 10M keys, it led both tracks, reducing matched chained time by 47–59%. At 10M keys, the ordinary point loop took 64.98 and 77.24 ns/query for the hinted heap, versus 169.40 and 213.90 ns for standard binary search. The unhinted Eytzinger variants lost to standard binary search on the 10M-key chained workloads. [Comparison statistics](benchmarks/poc-03/comparison/benchstat.txt), [Matched hint statistics](benchmarks/poc-03/comparison/prefetch-benchstat.txt), [Raw comparison](benchmarks/poc-03/comparison/bench.txt)

A clustered workload at 4.2M keys with seed 20261213 confirmed the 64 B hint as the fastest measured variant in both tracks. Its chained medians were 65.93 and 97.42 ns/query, which were 40% and 44% below the matched unhinted ARM64 medians. Keep the portable Go heap as the small-set control and the 64 B hint as the large-set control on this host. The hint geometry and timing comparison provide no measurement of cache-line size or miss counts. [Confirmation statistics](benchmarks/poc-03/confirmation/prefetch-benchstat.txt), [Raw confirmation](benchmarks/poc-03/confirmation/bench.txt)

All 1,040 lookup measurements reported zero B/op and allocations/op. The Go and ARM64 heaps retain the same allocated key storage. On this host their structural size is the key bytes plus 176 B for the heap header, index zero and reserved alignment space, compared with the sorted adapter's key bytes plus 24 B. Occupancy excludes the reserved alignment space and counts the unused logical slot zero.

```sh
GOMAXPROCS=1 sh scripts/benchmark.sh /tmp/simdtree-poc03 \
  -count=10 -benchtime=20ms -args -sizes=1000,4194304,10000000 \
  -modes=point,chained -distributions=sparse -patterns=mixed -queries=131072
benchstat -filter '.unit:ns/op' -col /impl -row '/mode,/key,/keys' \
  -ignore .fullname /tmp/simdtree-poc03/bench.txt
```

## POC-04 scalar multiway tree

The principal width sweep used ordinary binary search within each node. All variants ran on Apple M3 with Go 1.27.2, `GOMAXPROCS=1`, sparse keys, the same 131,072 mixed hit/gap-miss queries, and ten 20 ms samples per case. The table gives median ns/query. The scalar column reports the width with the lowest observed median in each row.

| Track | Keys | Key width | Standard library | Go Eytzinger | 64 B hinted Eytzinger | Scalar separators | Scalar median |
| --- | ---: | --- | ---: | ---: | ---: | ---: | ---: |
| Chained | 1,000 | 32 bit | 35.69 | 22.49 | 27.44 | 8 | 45.79 |
| Chained | 1,000 | 64 bit | 35.68 | 20.90 | 26.00 | 32 | 45.38 |
| Chained | 4,194,304 | 32 bit | 128.15 | 90.29 | 54.79 | 32 | 111.00 |
| Chained | 4,194,304 | 64 bit | 263.9 | 167.2 | 101.6 | 16 | 125.0 |
| Chained | 10,000,000 | 32 bit | 201.3 | 219.2 | 118.5 | 16 | 140.9 |
| Chained | 10,000,000 | 64 bit | 269.8 | 351.6 | 149.4 | 16 | 181.3 |
| Point | 10,000,000 | 32 bit | 168.1 | 97.51 | 64.16 | 32 | 129.4 |
| Point | 10,000,000 | 64 bit | 208.3 | 133.2 | 73.83 | 16 | 169.4 |

The scalar tree beat standard binary search by 30–33% on the 10M-key chained cases. Hinted Eytzinger led both large workloads. On the 1K-key fixture the scalar tree trailed standard binary search at every measured width. At 10M keys, widening from 16 to 128 separators reduced depth from six to four and increased chained latency for both widths. The measurements include arithmetic address computation. Isolating that cost requires a layout-matched pointer control. [Width sweep statistics](benchmarks/poc-04/comparison/benchstat.txt), [raw width sweep](benchmarks/poc-04/comparison/bench.txt)

At width 16 the 1K-key tree holds 1,008 lanes, with eight padding lanes. On this host it retains 4,080 bytes for `uint32` and 8,112 bytes for `uint64`. At 10M keys, the measured widths divide the key count exactly and retain the key array plus a 48-byte tree header. The benchmark reports structural storage before allocator size-class rounding. Lookup variants reported zero B/op and zero allocs/op.

At 1,048,576 keys, width-16 construction took 0.533 ms for `uint32` and 0.667 ms for `uint64`, compared with 0.186 ms and 0.266 ms for the sorted copy. Width 128 had the lowest construction medians among the tree widths, at 0.419 ms and 0.575 ms. Construction includes ordered-input validation and the in-order layout pass. The sorted comparison copies already sorted inputs. [Construction statistics](benchmarks/poc-04/build/benchstat.txt), [raw construction measurements](benchmarks/poc-04/build/bench.txt)

An isolated, cache-resident node benchmark found early-exit linear selection 38–46% faster than binary selection across widths 8–32 for both key widths. This measures slot selection alone. [Slot statistics](benchmarks/poc-04/slots/benchstat.txt), [raw slot measurements](benchmarks/poc-04/slots/bench.txt)

The matched tree comparison varied the search within each node while holding the layout, child arithmetic, equality exit, and query trace constant. It measured widths 8 and 16, both key widths, and both timing modes at 1K and 4.2M keys. Borrow-based selection improved every 4.2M-key case and regressed the 1K-key chained width-8 cases by 4–7%. Linear selection reduced median time by 25–37% across the 16 cases. The table gives chained medians in ns/query at width 16. [Strategy statistics](benchmarks/poc-04/strategies/benchstat.txt), [binary run](benchmarks/poc-04/strategies/binary/bench.txt), [borrow run](benchmarks/poc-04/strategies/borrow/bench.txt), [linear run](benchmarks/poc-04/strategies/linear/bench.txt)

| Keys | Key width | Binary | Unsigned borrow | Linear |
| ---: | --- | ---: | ---: | ---: |
| 1,000 | 32 bit | 47.75 | 47.54 | 29.97 |
| 1,000 | 64 bit | 47.41 | 46.87 | 29.88 |
| 4,194,304 | 32 bit | 113.15 | 108.05 | 72.17 |
| 4,194,304 | 64 bit | 130.60 | 119.95 | 87.35 |

The untagged build uses ordinary binary selection and reproduces the principal width sweep. Test-build flag `-tags=simdtree_branch_minimized` chooses borrow-based selection, and `-tags=simdtree_linear` chooses linear selection. Strategy choice is at compile time. The linear build provides the strongest observed scalar control for the measured widths. Comparing that build at 10M keys and at the remaining widths is a separate measurement.

```sh
GOMAXPROCS=1 sh scripts/benchmark.sh /tmp/simdtree-poc04 \
  -bench '^BenchmarkSearch$/^key=(uint32|uint64)$/^keys=(1000|4194304|10000000)$/^dist=sparse$/^mode=(point|chained)$/^access=mixed$/^impl=(stdlib|eytzinger-go|eytzinger-prefetch64|scalar-w(2|4|8|16|32|64|128))$' \
  -count=10 -benchtime=20ms -args -sizes=1000,4194304,10000000 \
  -modes=point,chained -distributions=sparse -patterns=mixed -queries=131072
benchstat -filter '.unit:ns/op' -col /impl -row '/mode,/key,/keys' \
  -ignore .fullname /tmp/simdtree-poc04/bench.txt
```

## POC-05 ARM64 NEON traversal

The M3 comparison held the breadth-first layout, key slab, equality exit, and query trace constant between the linear scalar and NEON variants. The fused NEON loop broadcasts the query once and keeps traversal state in registers. The per-node version uses the same vector loop and horizontal reduction through a separate call for each node. It broadcasts the query in each call and retains Go traversal and slice bounds checks. Their comparison measures the effect of fusing the traversal as a whole. [Linked ARM64 disassembly](benchmarks/poc-05/arm64-disassembly.txt)

The runs used Go 1.27.2, `GOMAXPROCS=1`, sparse keys, and a common 131,072-query trace with mixed hits and gap misses. Each configuration has ten 20 ms samples for both the ordinary point loop and dependency-chained lookup. The table shows chained medians in ns/query for the 16-separator tree and its controls.

| Keys | Key width | Standard library | Go Eytzinger | 64 B hinted Eytzinger | Linear scalar | Per-node NEON | Fused NEON |
| ---: | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 1,000 | 32 bit | 37.16 | 22.48 | 27.45 | 30.54 | 38.28 | 32.05 |
| 1,000 | 64 bit | 36.61 | 20.77 | 25.98 | 29.64 | 42.13 | 35.55 |
| 4,194,304 | 32 bit | 126.0 | 90.14 | 57.34 | 75.21 | 86.05 | 68.95 |
| 4,194,304 | 64 bit | 277.0 | 183.5 | 105.7 | 95.68 | 105.7 | 92.38 |
| 10,000,000 | 32 bit | 192.7 | 216.7 | 117.5 | 92.34 | 109.7 | 78.88 |
| 10,000,000 | 64 bit | 269.5 | 346.6 | 151.2 | 127.6 | 166.4 | 151.4 |

The fused loop reduced median time by 9–28% relative to calling NEON once per node across the 24 matched cases. For the 10M-key `uint32` chained case at width 16, it was 59% below standard binary search, 33% below hinted Eytzinger, and 15% below the matched scalar tree. For the 10M-key `uint64` case at width 16, it was 19% slower than the scalar tree and essentially even with hinted Eytzinger. At 1K keys the portable Eytzinger baseline led both tracks, and fused NEON increased chained time against the corresponding scalar tree at both measured widths. The 4.2M-key `uint64` width-16 scalar versus fused difference was inconclusive. On the 10M-key ordinary point loop, hinted Eytzinger led both widths at 62.40 and 84.03 ns/query. [Matched scalar statistics](benchmarks/poc-05/matched-benchstat.txt), [traversal statistics](benchmarks/poc-05/traversal-benchstat.txt), [full comparison](benchmarks/poc-05/fused/benchstat.txt)

All 1,080 lookup samples reported zero B/op and zero allocs/op. Within each width, the tree variants retain the same key slab and header. The native tests check all configured tree widths and partial final-node lengths against binary search. A guard-page test places a node immediately before a protected page and exercises every width for both key types. The fused traversal passed native fuzzing, and both native traversals passed race tests. Linux ARM64 and AMD64 checks cross-compiled the tests. [Fused raw output](benchmarks/poc-05/fused/bench.txt), [per-node raw output](benchmarks/poc-05/slot/bench.txt)

```sh
GOMAXPROCS=1 sh scripts/benchmark.sh /tmp/simdtree-poc05-fused \
  -tags=simdtree_linear \
  -bench '^BenchmarkSearch$/^key=(uint32|uint64)$/^keys=(1000|4194304|10000000)$/^dist=sparse$/^mode=(point|chained)$/^access=mixed$/^impl=(stdlib|eytzinger-go|eytzinger-prefetch64|scalar-w(8|16)|neon-w(8|16))$' \
  -count=10 -benchtime=20ms -args -sizes=1000,4194304,10000000 \
  -modes=point,chained -distributions=sparse -patterns=mixed -queries=131072
GOMAXPROCS=1 sh scripts/benchmark.sh /tmp/simdtree-poc05-slot \
  -tags='simdtree_linear simdtree_neon_slot' \
  -bench '^BenchmarkSearch$/^key=(uint32|uint64)$/^keys=(1000|4194304|10000000)$/^dist=sparse$/^mode=(point|chained)$/^access=mixed$/^impl=neon-w(8|16)$' \
  -count=10 -benchtime=20ms -args -sizes=1000,4194304,10000000 \
  -modes=point,chained -distributions=sparse -patterns=mixed -queries=131072
benchstat -filter '.unit:ns/op AND /impl:/^neon-/' \
  -row '/mode,/key,/keys,/impl' -ignore .fullname \
  /tmp/simdtree-poc05-slot/bench.txt /tmp/simdtree-poc05-fused/bench.txt
```

## POC-06 homogeneous widths, alignment, and addressing

The Apple M3 sweep used Go 1.27.2, `GOMAXPROCS=1`, 131,072 mixed queries on sparse keys, ten repetitions per case and a 20 ms target per repetition. The fused NEON loop and `simdtree_linear` scalar reference used the same packed nodes. The sweep included strides of 16, 32, 64, 128, 256 and 512 bytes for each key type, plus logical fanouts of 8, 16, 32 and 64. The corresponding strides for those fanouts were 28, 60, 124 and 252 bytes for `uint32`, and 56, 120, 248 and 504 bytes for `uint64`. The shared width list also measured 8 bytes for `uint32` and 1,024 bytes for `uint64`. The table lists the number of separators and the lowest observed median ns/query within the requested strides and fanouts. [Raw width sweep](benchmarks/poc-06/sweep/bench.txt), [benchstat](benchmarks/poc-06/sweep/benchstat.txt)

| Key type | Keys | Track | Lowest linear median | Lowest NEON median | Fastest separate baseline |
| --- | ---: | --- | ---: | ---: | ---: |
| uint32 | 1,000 | Point | 32 / 27.77 | 31 / 24.28 | Go Eytzinger / 8.09 |
| uint32 | 1,000 | Chained | 31 or 32 / 27.18 | 32 / 29.00 | Go Eytzinger / 22.48 |
| uint32 | 4,194,304 | Point | 31 / 69.83 | 32 / 63.31 | Hinted Eytzinger / 27.53 |
| uint32 | 4,194,304 | Chained | 31 / 69.34 | 16 / 66.04 | Hinted Eytzinger / 57.30 |
| uint32 | 10,000,000 | Point | 32 / 83.51 | 32 / 72.84 | Hinted Eytzinger / 60.84 |
| uint32 | 10,000,000 | Chained | 32 / 86.29 | 16 / 82.03 | Hinted Eytzinger / 121.05 |
| uint64 | 1,000 | Point | 32 / 27.02 | 31 / 32.80 | Go Eytzinger / 8.47 |
| uint64 | 1,000 | Chained | 32 / 26.78 | 15 / 35.74 | Go Eytzinger / 20.91 |
| uint64 | 4,194,304 | Point | 16 / 82.57 | 16 / 89.25 | Hinted Eytzinger / 55.07 |
| uint64 | 4,194,304 | Chained | 16 / 84.24 | 8 / 93.31 | Hinted Eytzinger / 107.35 |
| uint64 | 10,000,000 | Point | 16 / 117.70 | 16 / 158.25 | Hinted Eytzinger / 73.64 |
| uint64 | 10,000,000 | Chained | 16 / 128.45 | 16 / 151.20 | Hinted Eytzinger / 158.10 |

At 10M chained `uint32` keys, fused NEON widths 16 and 32 were statistically indistinguishable in the first sweep at 82.03 and 82.23 ns/query (p = 1.000). An independent query seed measured 81.34 and 78.98 ns/query, respectively. Width 32 merits carrying forward for that workload. At width 128, the tree dropped to four populated levels and climbed to 168.1 ns/query. Widths 16 and 32 had six and five levels, respectively. Each of those 10M `uint32` layouts used 100% of stored lanes and retained 40,000,048 bytes on this host. The fastest 10M `uint64` tree used linear width 16 in both runs, at 128.45 and 138.3 ns/query chained. It had six levels, 100% occupancy and 80,000,048 retained bytes. [Confirmation run](benchmarks/poc-06/confirmation/benchstat.txt), [raw stride, depth and retention metrics](benchmarks/poc-06/sweep/bench.txt)

Power-of-two fanout changes node stride and tree shape while the generic kernel still uses its existing child arithmetic. On 10M chained `uint32` keys, fused widths 15 and 31 took 102.90 and 118.05 ns/query, compared with 82.03 and 82.23 ns/query for widths 16 and 32. The 63-separator linear `uint32` tree did improve its adjacent pair, at 108.0 ns/query versus 114.7 for width 64. None of the power-of-two fanouts had the lowest observed chained median at 10M, and the experiment provides no separate timing for a shift-based child computation. [Width sweep statistics](benchmarks/poc-06/sweep/benchstat.txt)

### Matched controls

The separate alignment and addressing experiments both used 131,072 shuffled hit/gap queries on equally spaced keys and dependency-chained traversal. Each variant ran ten 20 ms repetitions. The alignment experiment kept the stride and NEON kernel fixed. Every naturally allocated slab observed in this run already had residue zero modulo 128. Explicit 128-byte alignment produced the same residue. The explicit 64-byte variant deliberately used residue 64 modulo 128 to distinguish the placements. Either explicit variant retained 124 extra bytes for `uint32` and 120 for `uint64`. At 10M keys with a 128-byte stride, natural, 64-only and explicit 128-byte placements took 77.53, 113.95 and 76.94 ns/query for `uint32`, and 138.2, 188.0 and 140.9 ns/query for `uint64`. The 64-only placement regressed by 47% and 36% (p < 0.001 in both cases). Differences between explicit 128-byte and natural at that stride were inconclusive. All 64-byte stride cases also put successive nodes at alternating residues, so the base address alone cannot make every node 128-byte aligned. [Alignment statistics](benchmarks/poc-06/alignment/benchstat.txt), [recorded address residues and slack](benchmarks/poc-06/alignment/bench.txt)

The addressing control used the same key slab and linear separator selection. It replaced the first-child calculation with a machine-word index load and added the selected slot. At 10M keys and width 16, the table raised latency from 88.56 to 108.20 ns/query for `uint32` and from 106.1 to 132.7 ns/query for `uint64`. The 625,000 entries occupied 5,000,000 bytes plus a 32-byte wrapper on this host. This is an end-to-end comparison of arithmetic and an index table with an extra entry load and wrapper. Instruction latency and other pointer layouts require separate measurements. [Addressing statistics](benchmarks/poc-06/addressing/benchstat.txt), [raw retention metrics](benchmarks/poc-06/addressing/bench.txt)

The slot microbenchmark used a single resident node and ten 30 ms repetitions. The split NEON variant loads two vectors together and accumulates their counts independently before combining them for the horizontal reduction. At 512 bytes it reduced median selection time from 17.59 to 10.34 ns for `uint32` and from 17.52 to 10.09 ns for `uint64`. At 64 and 128 bytes it reduced medians by 13–19% across the two key types. At 32 bytes it was inconclusive for `uint32` and 5.3% slower for `uint64`. This tests slot selection alone. The split kernel is an experimental control and the full-tree results above use the original fused traversal. Every timed lookup and slot sample reported zero allocations. [Reduction statistics](benchmarks/poc-06/reduction/benchstat.txt), [raw reduction run](benchmarks/poc-06/reduction/bench.txt)

### Reproduce

Each directory contains the command arguments and environment. The primary and supplemental invocations are below. Benchmark summaries filter on `.unit:ns/op`. Use `-col /impl -row '/mode,/key,/keys'` for the width sweep and confirmation.

```sh
GOMAXPROCS=1 sh scripts/benchmark.sh /tmp/simdtree-poc06-sweep \
  -tags=simdtree_linear \
  -bench '^BenchmarkSearch$/^key=(uint32|uint64)$/^keys=(1000|4194304|10000000)$/^dist=sparse$/^mode=(point|chained)$/^access=mixed$/^impl=(stdlib|eytzinger-go|eytzinger-prefetch64|scalar-w(2|4|7|8|15|16|31|32|63|64|128)|neon-w(2|4|7|8|15|16|31|32|63|64|128))$' \
  -count=10 -benchtime=20ms -args -sizes=1000,4194304,10000000 \
  -modes=point,chained -distributions=sparse -patterns=mixed -queries=131072
GOMAXPROCS=1 SIMDTREE_BENCH_PACKAGE=./immutable sh scripts/benchmark.sh /tmp/simdtree-poc06-alignment \
  -tags=simdtree_linear -bench '^BenchmarkNodeAlignment$' -count=10 -benchtime=20ms
GOMAXPROCS=1 SIMDTREE_BENCH_PACKAGE=./immutable sh scripts/benchmark.sh /tmp/simdtree-poc06-addressing \
  -tags=simdtree_linear -bench '^BenchmarkChildAddress$' -count=10 -benchtime=20ms
GOMAXPROCS=1 SIMDTREE_BENCH_PACKAGE=./internal/neon sh scripts/benchmark.sh /tmp/simdtree-poc06-reduction \
  -bench '^BenchmarkSlotReduction$' -count=10 -benchtime=30ms
```

## POC-07 variable-width levels

The directory variants each use the same per-node NEON slot kernel, lower-bound rules, arithmetic child index, and slab construction. The controls use one repeated width of 8, 16, or 32 separators. Variable schedules use 8→16→32 and 32→16→8, plus 8→16 and 32→16 to vary the root alone while repeating 16 below it. The last configured width repeats in every remaining level. The packed controls use fused NEON or linear scalar traversal. [Directory layout](ARCHITECTURE.md#layout-experiments)

The Apple M3 sweep used 1,000, 4,194,304, and 10,000,000 sparse keys of each type, identical mixed traces of 131,072 queries, ten 20 ms repetitions, and `GOMAXPROCS=1`. The holdout used 10,000,000 clustered keys and seed 20261217. The table selects the lowest observed median in each group at 10,000,000 keys. Times are ns/query. [Sparse raw runs and statistics](benchmarks/poc-07/sweep), [clustered holdout](benchmarks/poc-07/holdout)

| Distribution | Key type | Track | Lowest variable median | Lowest homogeneous directory median | Lowest packed tree median | Hinted Eytzinger |
| --- | --- | --- | ---: | ---: | ---: | ---: |
| Sparse | uint32 | Point | 113.30 | 99.89 (16) | 83.85 (NEON 16) | 63.34 |
| Sparse | uint32 | Chained | 107.20 | 102.75 (32) | 81.47 (NEON 32) | 122.10 |
| Sparse | uint64 | Point | 166.20 | 164.90 (16) | 125.90 (scalar 16) | 73.84 |
| Sparse | uint64 | Chained | 185.90 | 170.80 (16) | 125.60 (scalar 16) | 149.40 |
| Clustered | uint32 | Point | 81.48 | 81.63 (16) | 60.94 (NEON 16) | 51.85 |
| Clustered | uint32 | Chained | 91.68 | 88.35 (32) | 66.63 (scalar 16) | 91.37 |
| Clustered | uint64 | Point | 123.30 | 118.55 (16) | 79.75 (scalar 16) | 66.53 |
| Clustered | uint64 | Chained | 128.90 | 125.25 (16) | 78.69 (scalar 16) | 111.35 |

The 32→16 schedule had the lowest variable median in every 10M-key row. Its clustered `uint32` point median was statistically indistinguishable from constant width 16 (p = 0.723). Constant-width directories had lower medians in the other rows. Packed homogeneous trees led the chained comparisons at 10M, and prefetched Eytzinger led point lookups there. The measurements give no consistent latency advantage to varying width by level. Keep the variable schedules as benchmark controls. [Sparse benchstat](benchmarks/poc-07/sweep/benchstat.txt), [holdout benchstat](benchmarks/poc-07/holdout/benchstat.txt)

A separate sparse run used the `simdtree_neon_slot` build so both the packed and homogeneous-directory controls called the same per-node kernel. At width 16 the directory increased the `uint32` chained median from 120.9 to 130.5 ns/query (p = 0.006). At width 32 it reduced the `uint64` chained median from 206.7 to 201.7 ns/query (p = 0.002). The other six pairs were inconclusive in benchstat. The matched comparison includes the forms of Go traversal and their bounds checks, alongside the directory access itself. The fused controls use a distinct traversal and measure the combined effect. [Matched per-node results](benchmarks/poc-07/matched-slot/benchstat.txt)

The directory uses 24 B per populated level and a 48 B index header on this host. At 10M keys the measured schedules populated five to eight levels and retained the key payload plus 168–240 B. The 32→16 schedule retained 40,000,192 B with `uint32` and 80,000,192 B with `uint64`. Its directory occupied 144 B. Its root starts at key index zero, and its second level starts at key index 32 with a stride of 64 B or 128 B for the two key types. The final node stores only its live lanes, yielding 100% lane occupancy at every size. All 2,360 lookup samples reported zero allocations. [Raw memory and allocation measurements](benchmarks/poc-07/sweep/bench.txt)

```sh
GOMAXPROCS=1 sh scripts/benchmark.sh /tmp/simdtree-poc07-sweep \
  -tags=simdtree_linear \
  -bench '^BenchmarkSearch$/^key=(uint32|uint64)$/^keys=(1000|4194304|10000000)$/^dist=sparse$/^mode=(point|chained)$/^access=mixed$/^impl=(stdlib|eytzinger-go|eytzinger-prefetch64|scalar-w(16|32)|neon-w(16|32)|levels-w.*)$' \
  -count=10 -benchtime=20ms -args -sizes=1000,4194304,10000000 \
  -modes=point,chained -distributions=sparse -patterns=mixed -queries=131072
benchstat -filter '.unit:ns/op' -table /dist -row '/key,/keys,/mode' \
  -col '/impl@(levels-w16 levels-w8 levels-w32 levels-w8-16-32 levels-w32-16-8 levels-w8-16 levels-w32-16 neon-w16 neon-w32 scalar-w16 scalar-w32 eytzinger-go eytzinger-prefetch64 stdlib)' \
  -ignore .fullname /tmp/simdtree-poc07-sweep/bench.txt
```

The [holdout environment](benchmarks/poc-07/holdout/environment.txt) and [matched-slot environment](benchmarks/poc-07/matched-slot/environment.txt) preserve the exact argument lists for those runs.

## POC-08 fixed and recursive subtree blocks

The experiment holds the width-16 logical tree, unsigned NEON slot search, and one 32-bit physical offset per node constant across three placements. Mapped BFS retains level order. Fixed blocks emit a root and its children together, then pack the frontier subtrees left to right. Recursive blocks split the remaining height in half, recursively packing the upper part followed by each lower subtree. Binary van Emde Boas (vEB) applies the same recursive rule to a binary heap and uses scalar comparisons. Each mapping covers only live keys. Construction temporarily retains the source breadth-first layout.

The Apple M3 run used Go 1.27.2, one Go processor, ten 20 ms repetitions and 131,072 mixed sparse queries. These are medians in ns/query at 10M keys. The directory columns use fixed width 16 and the 32→16 schedule. [Full statistics including 1K](benchmarks/poc-08/sweep/benchstat.txt), [raw results](benchmarks/poc-08/sweep/bench.txt)

| Key | Mode | Mapped BFS | Fixed block | Recursive | Binary vEB | Directory 16 | Directory 32→16 | Fused 16 |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| uint32 | Point | 149.30 | 160.30 | 145.65 | 198.45 | 109.50 | 108.90 | 100.30 |
| uint32 | Chained | 152.55 | 158.55 | 188.50 | 236.55 | 117.60 | 118.00 | 98.53 |
| uint64 | Point | 221.30 | 229.70 | 216.20 | 233.90 | 178.30 | 181.65 | 157.45 |
| uint64 | Chained | 223.0 | 230.4 | 220.8 | 276.8 | 181.8 | 188.9 | 159.2 |

Recursive placement improved over fixed blocks by 6–9% in independent point loops and 4% for chained uint64. Chained uint32 had a higher recursive median and an inconclusive difference (p = 0.055). None of the recursive multiway comparisons with mapped BFS reached significance. The simpler fused layout led all mapped variants. Keep mapping-based packing experimental. PMU data was unavailable to attribute differences to cache or TLB behavior. [Fixed versus recursive](benchmarks/poc-08/sweep/packing-benchstat.txt)

At 10M keys the width-16 mapping occupies 2,500,000 bytes. The binary mapping occupies 40,000,000 bytes. Each adds a 64-byte header to the mapping and key payload. All 640 lookup samples reported zero allocations.

```sh
GOMAXPROCS=1 sh scripts/benchmark.sh /tmp/simdtree-poc08 -tags=simdtree_linear -bench '^BenchmarkSearch$/^key=(uint32|uint64)$/^keys=(1000|10000000)$/^dist=sparse$/^mode=(point|chained)$/^access=mixed$/^impl=(eytzinger-prefetch64|neon-w16|levels-w16|levels-w32-16|mapped-w16|blocked-w16|recursive-w16|veb)$' -count=10 -benchtime=20ms -args -sizes=1000,10000000 -modes=point,chained -distributions=sparse -patterns=mixed -queries=131072
benchstat -filter '.unit:ns/op' -row '/key,/keys,/mode' -col '/impl@(mapped-w16 blocked-w16 recursive-w16 veb levels-w16 levels-w32-16 neon-w16 eytzinger-prefetch64)' -ignore .fullname /tmp/simdtree-poc08/bench.txt
benchstat -filter '.unit:ns/op' -row '/key,/keys,/mode' -col '/impl@(blocked-w16 recursive-w16)' -ignore .fullname /tmp/simdtree-poc08/bench.txt
```

## POC-09 AMD64

The Intel Xeon 6975P-C GitHub VM ran Go 1.24.13 on Linux with GOMAXPROCS=1. Ten repeats used 131,072 mixed queries over 10M sparse keys. The table reports the lowest observed dependency-chained medians in ns/query and separator counts in parentheses.

| Type | Standard | Linear | AVX2 with AVX-512 disabled | AVX-512 |
|---|---:|---:|---:|---:|
| uint32 |295.15|170.05 (32)|178.00 (16)|123.55 (64)|
| uint64 |381.25|220.90 (16)|241.30 (64)|190.55 (16)|

AVX-512 led this sweep. The uint32 medians at 16 and 32 separators were close at 127.2 and 127.4 ns. The separate AVX2 run trailed the best linear medians. VM scheduling and separate processes limit small-difference claims. The x64 Eytzinger control uses portable Go without prefetch. Native guard-page, differential, feature-disabled, pure-Go, race and vet checks passed. All 1,280 lookup samples reported zero allocations. [Validation run](https://github.com/itsmontoya/simdtree/actions/runs/49015868331)

The [workflow](.github/workflows/amd64.yml) records both command lines. Run it on an x64 runner or use the adjacent environment files to repeat each command. Compare the [default dispatch](benchmarks/poc-09/default/benchstat.txt) and [AVX2-only](benchmarks/poc-09/avx2/benchstat.txt) summaries. The smaller 1K case and independent point results are included in both.

## POC-10 interleaved batches and concurrent readers

The benchmark advances up to 32 independent queries by one level at a time in the width-16 directory. It compares linear scalar selection and NEON across separators. A hybrid uses NEON across independent queries at the shared root, then across separators on each divergent path. The common root lets one broadcast serve four 32-bit or two 64-bit queries. Short query vectors at the end use ordinary slot selection. The serial directory control calls the same slot kernel for one complete path at a time.

The Apple M3 trials used ten repeats of 15 ms, one worker, 10M sparse keys and the same 131,072 mixed queries. The table reports medians in ns/query, including output writes and checksum work. Each batch-size link leads to the associated benchstat comparison against prefetched Eytzinger.

| Batch | Key | Prefetched Eytzinger | Fused NEON serial | Directory serial | Interleaved scalar | Interleaved NEON | Hybrid |
| ---: | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| [1](benchmarks/poc-10/batch-1/benchstat.txt) | uint32 | 75.69 | 84.36 | 106.85 | 121.20 | 135.55 | 128.50 |
| 1 | uint64 | 86.83 | 163.90 | 181.00 | 158.85 | 185.45 | 198.80 |
| [8](benchmarks/poc-10/batch-8/benchstat.txt) | uint32 | 66.30 | 86.37 | 111.70 | 90.97 | 61.02 | 59.25 |
| 8 | uint64 | 86.66 | 164.45 | 177.65 | 105.60 | 78.32 | 85.34 |
| [32](benchmarks/poc-10/batch-32/benchstat.txt) | uint32 | 65.34 | 80.01 | 108.85 | 89.02 | 54.30 | 52.23 |
| 32 | uint64 | 101.25 | 175.85 | 192.25 | 100.85 | 77.07 | 83.36 |

At batch 32 the hybrid processed 19.15M uint32 lookups/s and took 1.67 μs per batch. Interleaved NEON processed 12.98M uint64 lookups/s and took 2.47 μs per batch. These reduced time per query relative to prefetched Eytzinger by 20% and 24%, respectively (both p < 0.001). Several intervals are wide, including ±34% on the uint32 Eytzinger control. The hybrid's root treatment gave a small median advantage on uint32 and a regression on uint64 versus ordinary interleaved NEON. A single query pays for the window bookkeeping without independent paths to overlap. The batch variants remain experimental. [Raw batch timings](benchmarks/poc-10/batch-32/bench.txt)

In separate concurrent point trials, moving from one to four workers and matching GOMAXPROCS raised fused NEON throughput from 12.09 to 44.74 million lookups/s for uint32 and from 6.07 to 26.21 million for uint64. Prefetched Eytzinger led at four workers, with 57.04 and 40.28 million lookups/s respectively. All 540 batch and concurrent samples reported zero allocations. [One worker](benchmarks/poc-10/parallel-1/benchstat.txt), [four workers](benchmarks/poc-10/parallel-4/benchstat.txt)

Each environment file records its invocation. Repeat with batch sizes 1, 8 and 32 using a fresh directory each time.

```sh
GOMAXPROCS=1 sh scripts/benchmark.sh /tmp/simdtree-poc10-b32 -tags simdtree_linear \
  -bench '^BenchmarkSearch$/./././././^impl=(eytzinger-prefetch64|scalar-w16|neon-w16|levels-w16|interleaved-.*)$' \
  -count=10 -benchtime=15ms -args -sizes=10000000 -modes=batch \
  -patterns=mixed -distributions=sparse -queries=131072 -batch=32
benchstat -filter '.unit:ns/query' -row '/key' -col '/impl' -ignore .fullname /tmp/simdtree-poc10-b32/bench.txt
```

## POC-11 ordered access

The packed tree seeks along one path and walks qualifying subtrees in order, stopping when the caller breaks or its buffer fills. The experimental leaf index duplicates the last key of every nonfinal 16-key leaf in a directory. Every seventeenth boundary moves up one level recursively, so each boundary appears once in the directory. Unsigned strict-less selection routes equality to the owning leaf. A scan then copies contiguous keys.

The M3 ran ten repeats per case on 10 million sparse keys with Go 1.27.2 and one worker. Each scan used one of 8,192 deterministic existing starts and wrote exactly 16 or 1,024 keys. The chained point control used 131,072 mixed queries. Times include seeking.

| Median per operation | Sorted | Packed width 16 | Sorted leaves |
| --- | ---: | ---: | ---: |
| 16 keys, uint32 | 101.30 ns | 118.10 ns | 77.52 ns |
| 16 keys, uint64 | 113.55 ns | 128.40 ns | 87.95 ns |
| 1,024 keys, uint32 | 271.7 ns | 2,145.5 ns | 277.9 ns |
| 1,024 keys, uint64 | 535.1 ns | 2,227.5 ns | 618.9 ns |
| Chained point, uint32 | 235.60 ns | 89.45 ns | 115.90 ns |
| Chained point, uint64 | 270.8 ns | 167.8 ns | 173.0 ns |
| Build, uint32 | 1.397 ms | 4.974 ms | 2.195 ms |
| Build, uint64 | 2.855 ms | 6.304 ms | 4.864 ms |

Sorted leaves led short scans. For long scans the sorted array tied statistically on uint32 and led on uint64. The directory raised structural retention from 4.00 to 4.25 and 8.00 to 8.50 B/key. The packed point medians were lower, with wide uint32 confidence intervals. The experimental leaf and sorted controls assume validated input, while packed construction checks ordering. [Buffer scans](benchmarks/poc-11/buffer/benchstat.txt), [point results](benchmarks/poc-11/chained/benchstat.txt), [construction and preliminary iterator run](benchmarks/poc-11/scans/benchstat.txt)

The preliminary packed scan used a range loop over From, writing one value per iteration and breaking at capacity. That adapter allocated three times per scan. The final Scan adapter passes a bounded writer directly to the traversal. All 120 final scan trials and all 60 point trials reported zero allocations. Each directory includes raw output and environment flags. Reproduce the buffer run as follows.

```sh
GOMAXPROCS=1 sh scripts/benchmark.sh /tmp/simdtree-poc11-buffer \
  -bench '^BenchmarkSearch$/././././^impl=(stdlib|neon-w16|leaf-w16)$' \
  -benchtime=20ms -count=10 -args -sizes=10000000 -distributions=sparse \
  -modes=scan-short,scan-long -queries=8192
benchstat -filter '.unit:ns/op' -row '/mode,/key' -col '/impl' -ignore .fullname /tmp/simdtree-poc11-buffer/bench.txt
```

## POC-12 confirmation

On the Apple M3, the lowest observed chained latency at 100M sparse keys came from linear scalar selection. The matched width-32 run put NEON 2.8% ahead of prefetched Eytzinger for uint32 and 9.8% behind for uint64. Linear selection beat NEON for both. These figures apply to mixed random lower bounds with one query dependent on the preceding result.

| Keys | Type | Standard | Prefetched Eytzinger | Linear 16 | NEON 16 | NEON 32 |
|---:|---|---:|---:|---:|---:|---:|
|10M|uint32|204.0|129.6|108.4|92.93|89.24|
|10M|uint64|271.8|167.9|156.3|163.9|188.7|
|100M|uint32|458.1|222.4|227.7|236.3|216.6|
|100M|uint64|521.0|283.2|258.1|291.5|307.1|

The separate 100M run held width at 32. Linear, NEON and prefetched Eytzinger medians were 203.0, 215.2 and 221.6 ns/query for uint32 and 258.8, 310.6 and 282.9 for uint64. All 760 final measurements reported zero allocations.

Times are medians in ns/query over ten repetitions with Go 1.27.2, GOMAXPROCS=1 and seed 20261217. Each trial performs one full shuffled trace after oracle validation. The [1K through 10M sweep](benchmarks/poc-12/sizes/benchstat.txt) uses 131,072 queries. The [100M sweep](benchmarks/poc-12/large/benchstat.txt) and [width-32 comparison](benchmarks/poc-12/matched/benchstat.txt) use 524,288. Index payload at 100M is 400 or 800 MB plus 48 bytes for the tree header. The query stream occupies 2 or 4 MiB. These trials sample the index after warm-up and provide no direct measurement of cache residency.

The separate [10M latency sample](benchmarks/poc-12/latency/benchstat.txt) measures p50, p95 and p99 for 16,384 clock-inclusive lookups per trial. The short warmed trace and coarse clock quantization limit comparisons with chained latency. The median timer floor sometimes rounds to zero. Each directory includes the unmodified output and command arguments in environment.txt. Reproduce the largest sweep with a fresh output directory.

```sh
GOMAXPROCS=1 sh scripts/benchmark.sh /tmp/simdtree-large -tags simdtree_linear \
  -bench '^BenchmarkSearch$/./././././^impl=(stdlib|eytzinger-prefetch64|scalar-w16|neon-w16|neon-w32)$' \
  -count=10 -benchtime=524288x -args -sizes=100000000 -distributions=sparse \
  -queries=524288 -seed=20261217 -patterns=mixed -modes=chained
benchstat -filter '.unit:ns/op' -row '/key,/keys' -col /impl -ignore .fullname /tmp/simdtree-large/bench.txt
```

## POC-13 native map, B-tree and B+ tree

The comparison uses a pre-sized Go `map[K]struct{}`, [Google BTreeG v1.1.3](https://pkg.go.dev/github.com/google/btree@v1.1.3) at degree 32, and [dmitrydikun/bptree v0.2.0](https://pkg.go.dev/github.com/dmitrydikun/bptree@v0.2.0) at order 64. The external packages are test dependencies. The B+ tree stores an interface slot for every value even with an empty struct payload. Its memory figure applies to that implementation and node order. The packed tree uses 16 or 32 separators with linear scalar or fused NEON traversal.

Every implementation receives the same strictly increasing sparse keys and deterministic queries. A membership hit means the exact key exists. Lower bound returns the first key greater than or equal to the query, so a gap miss for membership can succeed as a lower bound. The map participates only in membership and construction. The ordered controls use the first result of AscendGreaterOrEqual or Iterator for bounds and continue in order for scans. Scans write into preallocated buffers starting at a random existing key with room for the requested length. The packed tree has one Scan implementation per width, shared by the point lookup kernels. On ARM64 its benchmark name uses the NEON label.

The host was the Apple M3 running Go 1.27.2 with GOMAXPROCS=4 and an 8 GiB Go memory limit. Single-reader modes run on one goroutine. Parallel uses four readers with disjoint query ordinals and reports aggregate operations per second. Timed reads include the common benchmark adapter. Each implementation is built once per size and key type per read invocation. Validation warms the query paths before timing. Repetitions share the index, map hash seed and trace. Independent map builds can have different hash seeds. These are warm-trace estimates, and the allocated size alone does not establish the cache miss rate.

### Construction and memory

All inputs were sorted before timing. The map and mutable trees insert keys one at a time in ascending order. SIMDTree validates the order and bulk builds the slab. The table includes only the index and its adapter in the post-GC heap delta, with the source slice kept live across both readings. Runtime noise matters most on small fixtures. B/op in the raw output counts total build allocations. Each 100M entry is a single build observation. The smaller sizes use three independent builds.

| 100M keys | uint32 seconds | uint64 seconds | uint32 bytes/key | uint64 bytes/key |
|---|---:|---:|---:|---:|
| Go map | 5.19 | 5.57 | 12.47 | 24.21 |
| Google B-tree | 8.14 | 7.79 | 10.84 | 19.10 |
| B+ tree | 14.05 | 14.47 | 47.87 | 56.13 |
| Packed width 32 | 0.047 | 0.072 | 4.00 | 8.00 |

At 10M keys the map used 15.58 and 30.26 bytes/key. The post-GC estimates vary with capacity. Both packed kernels use the same storage. [Builds through 10M](benchmarks/poc-13/construction/bench.txt), [100M builds](benchmarks/poc-13/large-build/bench.txt)

### Reads at 100M keys

Medians of ten repetitions with 65,536 queries per repetition. Exact membership and lower bound use dependent queries with equal numbers of hits and gap misses. Four-reader throughput is aggregate exact membership in millions of independent queries per second. Scan times include seeking to the start and writing the entire result. Dashes indicate an unavailable operation or a shared scan measured once.

| Key | Index | Exact ns | Lower bound ns | Four readers M/s | Scan 16 ns | Scan 1,024 ns |
|---|---|---:|---:|---:|---:|---:|
| uint32 | Go map | 89.49 | — | 50.79 | — | — |
| uint32 | Google B-tree | 633.50 | 650.10 | 5.98 | 688.95 | 3,496 |
| uint32 | B+ tree | 631.40 | 715.80 | 6.04 | 789.15 | 4,569.5 |
| uint32 | Scalar 16 | 209.95 | 215.70 | 17.73 | — | — |
| uint32 | NEON 16 | 166.45 | 207.95 | 29.78 | 300.10 | 2,401.5 |
| uint32 | Scalar 32 | 211.20 | 187.45 | 26.61 | — | — |
| uint32 | NEON 32 | 182.20 | 167.40 | 33.36 | 256.10 | 2,333.5 |
| uint64 | Go map | 94.43 | — | 42.87 | — | — |
| uint64 | Google B-tree | 688.50 | 701.55 | 5.43 | 723.35 | 3,639.5 |
| uint64 | B+ tree | 807.80 | 967.45 | 4.04 | 908.35 | 5,366 |
| uint64 | Scalar 16 | 272.70 | 270.80 | 10.92 | — | — |
| uint64 | NEON 16 | 282.75 | 298.40 | 16.03 | 349.55 | 2,450.5 |
| uint64 | Scalar 32 | 268.70 | 241.60 | 15.79 | — | — |
| uint64 | NEON 32 | 313.60 | 310.85 | 12.54 | 358.25 | 2,410.5 |

For exact membership at this size the map led both key types, including with four readers. For ordered queries the packed tree had lower median latency than either mutable tree. The strongest packed kernel varied across operations and key types. The system compressed memory during the large uint64 B+ tree run, so treat those timings as host-specific. The comparison covers fixed node orders and read-only access after sorted construction. It does not measure the value of incremental updates or the cost of rebuilding after edits.

[1K–10M sweep](benchmarks/poc-13/sweep/benchstat.txt) · [100M reads](benchmarks/poc-13/large/benchstat.txt)

### Sensitivity to query selection

With 524,288 mixed dependent queries per repetition, the 100M map medians held near 89.02 ns for uint32 and 92.27 ns for uint64. Scalar width 32 led the packed configurations at 196.85 and 257.80 ns respectively. The shorter trace had favored NEON for uint32. At 10M, increasing the trace from 16,384 to 524,288 raised map medians from 28.47 to 71.86 ns and 28.77 to 75.21 ns. These runs used separate builds. Trace reuse and run variability matter enough to warrant testing the deployment workload before selecting a kernel. [Longer traces](benchmarks/poc-13/long/benchstat.txt)

At 10M keys with 131,072 dependent queries, the map led the hit-only and gap-miss-only runs for both widths. For uint32 it took 32.14 ns on hits and 44.28 ns on misses. Its mixed median of 76.94 ns was close to NEON width 32 at 79.96 ns. Use the measured mixed workload directly since averaging the separate hit and miss times would underestimate its cost. [Hit, miss and mixed runs](benchmarks/poc-13/patterns/benchstat.txt)

### Reproduction

Each [run directory](benchmarks/poc-13) contains the exact arguments and environment in environment.txt, the raw Go output in bench.txt and a benchstat summary. The build runs predate the benchmark commit and used its local ARM64 implementation. To repeat the size sweep with a fresh output directory, run

```sh
GOMAXPROCS=4 GOMEMLIMIT=8GiB sh scripts/benchmark.sh /tmp/simdtree-competitive \
  -tags simdtree_linear -bench '^BenchmarkCompetitive$' -count=10 \
  -benchtime=16384x -timeout=60m -args -sizes=1000,10000,100000,1000000,10000000 \
  -distributions=sparse -queries=16384 -workers=4 -patterns=mixed \
  -modes=point,chained,parallel,scan-short,scan-long
benchstat -filter '.unit:ns/op' -row '/op,/mode,/access,/key,/keys' \
  -col /impl -ignore .fullname /tmp/simdtree-competitive/bench.txt
```

## POC-14 mutable and immutable trees

The [README](README.md#mutable-reads-and-writes-at-1-million-keys) compares the two width-32 trees with the same external indexes as POC-13. Tests used the Apple M3, Go 1.27.2, GOMAXPROCS=1 and ten repetitions. The immutable tree uses fused NEON point lookup. The mutable tree uses NEON inside individual pages. The original root layout benchmarks now live in `./immutable` and scalar slot benchmarks in `./internal/node`.

### Incremental writes

Each sample starts with a fresh index filled in ascending order with one million even keys. A seeded permutation selects 65,536 distinct odd keys in random order. For inserts, all are absent. For deletes, the same keys are added before timing. The map reserves space for the full set. Times include one adapter call per key. Setup, checking membership after each batch and undoing changes are outside timing. In the [raw output](benchmarks/poc-14/writes/bench.txt), ns/op and allocation metrics refer to the complete batch. [Benchstat](benchmarks/poc-14/writes/benchstat.txt) compares average ns/key across batches.

The mutable tree took median 170.00 and 208.50 ns per insert for uint32 and uint64. The sample did not establish an insertion advantage over Google B-tree. Median deletes took 102.50 and 171.50 ns. The Go map led all four measurements. Sorted construction left spare room in most leaves. These batches measure gap updates in that state. They do not establish sustained churn performance, split latency or concurrent write throughput. Splits can allocate new pages.

### Read and storage tradeoffs

The [read runs](benchmarks/poc-14/reads/benchstat.txt) used one million sorted sparse keys and the warmed mixed POC-13 query protocol. Mutable lower bounds took 105.80 and 178.10 ns for uint32 and uint64, against 57.57 and 72.32 ns for immutable. Mutable scans of 16 keys took 123.65 and 185.4 ns, with substantial variation on uint32. Mutable exact membership trailed both external trees on uint64 and led them on uint32.

[Construction](benchmarks/poc-14/build/benchstat.txt) used ascending insertion for mutable and sorted bulk loading for immutable. Median build times were 52.23 and 57.72 ms for mutable and 0.47 and 0.61 ms for immutable. Mutable retained 15.07 and 24.67 bytes/key versus 4.006 and 8.004 for immutable, using the POC-13 post-GC heap method. Linked pages support local edits, with a substantial memory and lookup cost on this workload.

### Reproduction on ARM64

```sh
GOMAXPROCS=1 sh scripts/benchmark.sh /tmp/simdtree14-writes \
  -bench '^BenchmarkUpdates$' -count=10 -benchtime=1x
GOMAXPROCS=1 sh scripts/benchmark.sh /tmp/simdtree14-reads \
  -bench '^BenchmarkCompetitive$/./././^impl=(mutable-w32|neon-w32|map|google|bplus)$' \
  -count=10 -benchtime=65536x -args -sizes=1000000 -distributions=sparse \
  -queries=65536 -patterns=mixed -modes=chained,scan-short
GOMAXPROCS=1 sh scripts/benchmark.sh /tmp/simdtree14-build \
  -bench '^BenchmarkCompetitive$/./././^impl=(mutable-w32|neon-w32)$' \
  -count=10 -benchtime=1x -args -sizes=1000000 -distributions=sparse -modes=build
benchstat -filter '.unit:ns/key' -row /op,/key -col /impl -ignore .fullname /tmp/simdtree14-writes/bench.txt
```

## POC-15 immutable KV

This private experiment tests whether separating keys from values makes a packed ordered index worth pursuing. All implementations return a value by copy and a presence bit. The two public set APIs stay unchanged.

| Label | Representation |
|---|---|
| split | Width-32 packed keys and matching values in separate slabs, searched with per-node NEON on Apple M3 |
| inline | The same packing order with interleaved key/value structs and binary search within each node |
| indirect | Packed keys with a parallel pointer slab referring to an owned sorted value array |
| map | Pre-sized Go map with typed values |
| bplus | dmitrydikun/bptree v0.2.0 at order 64 with boxed values |
| sorted | Two cloned sorted-order slices and Go binary search on the keys |

Go 1.27.2, Apple M3, GOMAXPROCS=1. Each sample uses 262,144 ascending keys of the form `4*i+2`. Payloads are fixed arrays of 1, 2, 4, 8, 16 or 32 unsigned 64-bit words. Every word depends on the key and position. Each workload shuffles 32,768 distinct ranks with a fixed seed. The mixed workload increments half of the keys by one to produce misses. The hit workload uses only present keys.

Each read sample builds a fresh index and validates every full result and presence bit against binary search before timing. The timed loop performs independent queries, consuming the first and last words of each return value. These are warm average times per lookup including adapter calls and value copies. They measure a different workload from dependent membership queries. Hardware counters were unavailable. A separate pure Go comparison controls for the difference in search kernels between split and inline layouts.

Each build sample starts with both source slices already sorted. The map and B+ tree insert entries individually. Split and indirect validate input order. Inline and sorted controls assume valid input. Heap measurements subtract pre-build live bytes from post-build live bytes after garbage collection and keep both source slices alive. Retained bytes include the lookup adapter and owned data. Temporary allocation is included in B/op.

The scan comparison starts at the same mixed queries, clamping starts near the end so 16 entries remain. Each call seeks and consumes 16 keys plus the first and last words of their values through a common iterator adapter. The adapter path allocated once per scan for split and sorted, and three times for the external B+ tree. All exact lookup samples reported zero allocations. Scans use only the layouts with an ordered iteration adapter.

### Decision

Keep the prototype internal. The Go map had the lowest mixed exact lookup median at every measured size. For uint32 with 256-byte values the gap narrowed to 86.20 ns for map versus 88.06 ns for split. The hit-only workload favored sorted slices at that size for both key types. Separating keys from values helped relative to inline storage even in the portable build. For example, with uint64 and 256-byte values the pure Go mixed median fell from 195.45 to 125.25 ns. Indirection added eight retained bytes per key on this machine and had inconsistent timing benefits.

The strongest case is short ordered reads over compact values. Split retained the same bytes per entry as sorted slices at the displayed precision. Its median 16-entry scan time was lower at 8 and 64 bytes for both key types. Benchstat found no significant difference between split and sorted at 256 bytes. Test a representative application trace, larger working sets and longer ranges before deciding on a public API. No mutable KV or persistence layer was evaluated.

Each table reports medians of ten samples. [Exact lookup statistics](benchmarks/poc-15/reads/benchstat.txt) · [Build and heap statistics](benchmarks/poc-15/build/benchstat.txt) · [Portable comparison](benchmarks/poc-15/purego/benchstat.txt) · [Scan statistics](benchmarks/poc-15/scan/benchstat.txt)

### Mixed exact lookups in ns

| Key | Value bytes | split | inline | indirect | sorted | map | bplus |
|---|---:|---:|---:|---:|---:|---:|---:|
| uint32 | 8 | 57.00 | 92.83 | 58.30 | 95.06 | 16.00 | 65.35 |
| uint32 | 16 | 57.65 | 96.09 | 57.28 | 90.34 | 22.30 | 69.06 |
| uint32 | 32 | 57.55 | 100.41 | 58.62 | 90.88 | 27.72 | 68.56 |
| uint32 | 64 | 62.17 | 119.20 | 65.21 | 89.69 | 36.72 | 68.59 |
| uint32 | 128 | 72.08 | 156.40 | 67.34 | 93.69 | 45.83 | 79.59 |
| uint32 | 256 | 88.06 | 187.85 | 92.29 | 112.20 | 86.20 | 116.60 |
| uint64 | 8 | 71.79 | 93.45 | 74.64 | 90.88 | 16.28 | 69.91 |
| uint64 | 16 | 74.11 | 98.90 | 74.20 | 93.12 | 22.52 | 71.02 |
| uint64 | 32 | 71.81 | 104.50 | 74.88 | 94.44 | 29.31 | 71.93 |
| uint64 | 64 | 76.48 | 118.90 | 81.88 | 93.78 | 36.50 | 75.82 |
| uint64 | 128 | 88.00 | 149.35 | 85.21 | 97.08 | 51.41 | 87.53 |
| uint64 | 256 | 110.90 | 170.15 | 117.65 | 115.70 | 96.92 | 126.50 |

### Successful exact lookups in ns

| Key | Value bytes | split | inline | indirect | sorted | map | bplus |
|---|---:|---:|---:|---:|---:|---:|---:|
| uint32 | 8 | 53.97 | 93.59 | 51.80 | 92.57 | 7.71 | 70.23 |
| uint32 | 16 | 50.59 | 95.86 | 50.37 | 98.10 | 29.91 | 76.42 |
| uint32 | 32 | 50.99 | 102.85 | 53.17 | 89.63 | 65.56 | 88.07 |
| uint32 | 64 | 69.25 | 122.55 | 81.62 | 93.10 | 67.80 | 93.81 |
| uint32 | 128 | 90.94 | 157.40 | 80.97 | 97.96 | 89.93 | 126.20 |
| uint32 | 256 | 173.10 | 208.15 | 178.05 | 144.35 | 190.20 | 228.65 |
| uint64 | 8 | 64.90 | 91.05 | 65.73 | 90.10 | 7.59 | 77.55 |
| uint64 | 16 | 65.04 | 97.38 | 67.50 | 99.60 | 29.92 | 89.98 |
| uint64 | 32 | 64.12 | 103.05 | 68.23 | 90.89 | 46.79 | 93.27 |
| uint64 | 64 | 83.47 | 115.20 | 104.85 | 93.37 | 66.64 | 118.20 |
| uint64 | 128 | 97.00 | 160.00 | 111.25 | 99.17 | 94.97 | 145.50 |
| uint64 | 256 | 195.55 | 204.80 | 212.25 | 174.60 | 192.50 | 239.10 |

### Retained heap in bytes per entry

| Key | Value bytes | split | inline | indirect | sorted | map | bplus |
|---|---:|---:|---:|---:|---:|---:|---:|
| uint32 | 8 | 12.00 | 16.00 | 20.00 | 12.00 | 36.08 | 55.86 |
| uint32 | 16 | 20.00 | 24.00 | 28.00 | 20.00 | 53.33 | 63.86 |
| uint32 | 32 | 36.00 | 40.00 | 44.00 | 36.00 | 96.08 | 79.86 |
| uint32 | 64 | 68.00 | 72.00 | 76.00 | 68.00 | 160.10 | 111.90 |
| uint32 | 128 | 132.00 | 136.00 | 140.00 | 132.00 | 288.10 | 175.90 |
| uint32 | 256 | 260.00 | 264.00 | 268.00 | 260.00 | 292.10 | 303.90 |
| uint64 | 8 | 16.00 | 16.00 | 24.00 | 16.00 | 36.08 | 64.12 |
| uint64 | 16 | 24.00 | 24.00 | 32.00 | 24.00 | 53.33 | 72.12 |
| uint64 | 32 | 40.00 | 40.00 | 48.00 | 40.00 | 96.08 | 88.12 |
| uint64 | 64 | 72.00 | 72.00 | 80.00 | 72.00 | 160.10 | 120.10 |
| uint64 | 128 | 136.00 | 136.00 | 144.00 | 136.00 | 288.10 | 184.10 |
| uint64 | 256 | 264.00 | 264.00 | 272.00 | 264.00 | 292.10 | 312.10 |

### Construction in milliseconds

| Key | Value bytes | split | inline | indirect | sorted | map | bplus |
|---|---:|---:|---:|---:|---:|---:|---:|
| uint32 | 8 | 0.20 | 0.28 | 3.84 | 0.09 | 2.18 | 27.01 |
| uint32 | 16 | 0.24 | 0.40 | 3.87 | 0.13 | 2.31 | 28.71 |
| uint32 | 32 | 0.39 | 0.62 | 4.04 | 0.22 | 4.90 | 28.01 |
| uint32 | 64 | 0.73 | 1.10 | 4.50 | 0.41 | 8.36 | 28.99 |
| uint32 | 128 | 1.90 | 2.10 | 1.42 | 0.90 | 12.82 | 30.02 |
| uint32 | 256 | 4.02 | 4.14 | 2.52 | 1.93 | 11.70 | 31.13 |
| uint64 | 8 | 0.25 | 0.18 | 2.39 | 0.15 | 2.24 | 28.21 |
| uint64 | 16 | 0.26 | 0.34 | 2.49 | 0.23 | 2.40 | 29.52 |
| uint64 | 32 | 0.45 | 0.66 | 6.07 | 0.28 | 4.56 | 29.10 |
| uint64 | 64 | 0.91 | 1.14 | 6.28 | 0.54 | 7.97 | 30.03 |
| uint64 | 128 | 1.83 | 2.07 | 6.63 | 0.94 | 12.99 | 31.69 |
| uint64 | 256 | 3.95 | 4.14 | 4.17 | 2.09 | 11.59 | 31.19 |

### Mixed exact lookups with pure Go in ns

| Key | Value bytes | split | inline |
|---|---:|---:|---:|
| uint32 | 8 | 90.50 | 91.47 |
| uint32 | 16 | 86.12 | 98.10 |
| uint32 | 32 | 88.22 | 106.65 |
| uint32 | 64 | 89.93 | 127.60 |
| uint32 | 128 | 98.89 | 150.20 |
| uint32 | 256 | 118.10 | 185.20 |
| uint64 | 8 | 88.73 | 92.86 |
| uint64 | 16 | 90.47 | 99.94 |
| uint64 | 32 | 91.81 | 106.10 |
| uint64 | 64 | 92.59 | 121.65 |
| uint64 | 128 | 103.05 | 156.75 |
| uint64 | 256 | 125.25 | 195.45 |

### Ordered scans of 16 entries in ns

| Key | Value bytes | split | sorted | bplus |
|---|---:|---:|---:|---:|
| uint32 | 8 | 93.41 | 129.05 | 264.05 |
| uint32 | 64 | 184.40 | 216.90 | 350.00 |
| uint32 | 256 | 482.75 | 483.50 | 631.55 |
| uint64 | 8 | 108.50 | 141.65 | 323.10 |
| uint64 | 64 | 209.05 | 236.65 | 363.00 |
| uint64 | 256 | 498.90 | 501.45 | 642.50 |

### Reproduce the KV comparison

Each [run directory](benchmarks/poc-15) contains the arguments, environment, raw output and benchstat summary. Run from the repository root with fresh output paths.

```sh
export SIMDTREE_BENCH_PACKAGE=./internal/kv GOMAXPROCS=1
sh scripts/benchmark.sh /tmp/kv-reads -bench '^BenchmarkKV$/./././^op=(hit|mixed)$' -count=10 -benchtime=32768x -timeout=30m
sh scripts/benchmark.sh /tmp/kv-build -bench '^BenchmarkKV$/./././^op=build$' -count=10 -benchtime=1x -timeout=30m
sh scripts/benchmark.sh /tmp/kv-purego -tags purego -bench '^BenchmarkKV$/././^impl=(split|inline)$/^op=mixed$' -count=10 -benchtime=32768x -timeout=30m
sh scripts/benchmark.sh /tmp/kv-scan -bench '^BenchmarkKVScan$' -count=10 -benchtime=32768x -timeout=30m
benchstat -filter '.unit:ns/op' -row /op,/key,/bytes -col /impl -ignore .fullname /tmp/kv-reads/bench.txt
```
