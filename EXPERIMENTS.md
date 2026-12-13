# Historical set experiments

This review covers retired set implementations. See the current [KV architecture](ARCHITECTURE.md) and [KV benchmarks](BENCHMARKS.md). The commands below require the [historical checkout](https://github.com/itsmontoya/simdtree/tree/bcde1f3d554de82f74171bb6b24b8a88aab65a34).

Keep the immutable, uniform-width breadth-first tree with arithmetic child addresses. On the Apple M3, start with linear scalar selection at width 32 for 100M-key dependency chains. At 10M keys, fused NEON competed well for 32-bit keys and linear scalar led for 64-bit keys. The width is explicit because the best measured choice depends on CPU, key type, dataset and whether successive queries are independent.

The primary latency comparison uses a chain in which the previous answer decodes the next query. The point loop allows overlap between independent calls. The numbers below are medians of ten repetitions on identical traces within each comparison. Separate runs illustrate sensitivity to workload and machine conditions. [Benchmark protocol](https://github.com/itsmontoya/simdtree/blob/bcde1f3d554de82f74171bb6b24b8a88aab65a34/BENCHMARKS.md#timing-and-memory-accounting)

## 1. Which branching factors performed best?

For 10 million sparse keys and a shuffled mix of hits and gap misses, these were the lowest observed chained medians within the indicated sweeps. Fanout is one more than separator count.

| CPU and kernel | uint32 fanout | ns/query | uint64 fanout | ns/query |
| --- | ---: | ---: | ---: | ---: |
| Apple M3 NEON | 17 | 82.03 | 17 | 151.20 |
| Apple M3 linear scalar | 33 | 86.29 | 17 | 128.45 |
| Xeon 6975P-C AVX-512 | 65 | 123.55 | 17 | 190.55 |
| Xeon 6975P-C AVX2 | 17 | 178.00 | 65 | 241.30 |
| Xeon 6975P-C linear scalar | 33 | 170.05 | 17 | 220.90 |

On the M3, NEON fanouts 17 and 33 were indistinguishable for 32-bit keys in the first sweep. Fanout 33 led on the second seed. Xeon AVX-512 fanouts 17 and 33 were close to 65 on 32-bit keys. The hosted Xeon used a different toolchain and the AVX2-only run used a separate process. Treat these as starting points for local tuning. [M3 sweep](https://github.com/itsmontoya/simdtree/blob/bcde1f3d554de82f74171bb6b24b8a88aab65a34/BENCHMARKS.md#poc-06-homogeneous-widths-alignment-and-addressing), [Xeon sweep](https://github.com/itsmontoya/simdtree/blob/bcde1f3d554de82f74171bb6b24b8a88aab65a34/BENCHMARKS.md#poc-09-amd64)

## 2. Does SIMD beat scalar on identical nodes?

Sometimes. At 10M keys and width 16 on the M3, fused NEON reduced chained time from 92.34 to 78.88 ns for 32-bit keys and increased it from 127.6 to 151.4 ns for 64-bit keys. Fusing traversal reduced time by 9–28% versus a Go loop calling NEON per node. On Xeon, AVX-512 led linear scalar at width 16 for both key types. The best measured AVX2-only medians trailed the best scalar widths. [Matched M3 comparison](https://github.com/itsmontoya/simdtree/blob/bcde1f3d554de82f74171bb6b24b8a88aab65a34/BENCHMARKS.md#poc-05-arm64-neon-traversal), [Xeon statistics](benchmarks/poc-09/default/benchstat.txt)

In that matched 32-bit M3 case, 78.88 ns was 2.44× faster than standard search at 192.7 ns and 33% lower latency than prefetched Eytzinger at 117.5 ns. The 15% reduction against linear scalar missed the 20% target. The 64-bit case missed all three targets. These results support the feasibility of the design and rule out a universal speedup.

## 3. Does greater fanout reduce latency?

Only up to a point. At 10M 32-bit keys, moving from width 16 to 128 cut depth from six to four levels and increased chained NEON latency from 82.03 to 168.1 ns. Width 128 reads up to 512 bytes per node. A reduction in dependent node visits can be outweighed by the work at each node. [Width and depth measurements](benchmarks/poc-06/sweep/bench.txt)

## 4. Does arithmetic addressing help?

Yes against the tested stored-index alternative. Replacing the first-child formula with an index load at width 16 cost another 5,000,032 bytes for 10M keys. Chained latency rose from 88.56 to 108.20 ns and from 106.1 to 132.7 ns for 32- and 64-bit keys respectively. The test includes both memory and computation effects. [Addressing comparison](https://github.com/itsmontoya/simdtree/blob/bcde1f3d554de82f74171bb6b24b8a88aab65a34/BENCHMARKS.md#matched-controls)

## 5. Do heterogeneous levels help?

The best variable schedule trailed the best fixed schedule with the same directory and slot engine on both chained 10M sparse workloads. For 32-bit keys the medians were 107.20 versus 102.75 ns. For 64-bit keys they were 185.90 versus 170.80 ns. The clustered holdout supported the same decision. Keep fixed widths. [Variable-level trials](https://github.com/itsmontoya/simdtree/blob/bcde1f3d554de82f74171bb6b24b8a88aab65a34/BENCHMARKS.md#poc-07-variable-width-levels)

## 6. Does recursive spatial packing help?

Recursively grouping levels beat fixed two-level blocks on the independent point loops and the chained 64-bit case. It showed no significant gain over breadth-first placement with an identical offset table. Directly addressed fused traversal led all three mapped layouts. This limits the case for the tested packing scheme. A different address function would need its own test. [Fixed, recursive and van Emde Boas comparison](https://github.com/itsmontoya/simdtree/blob/bcde1f3d554de82f74171bb6b24b8a88aab65a34/BENCHMARKS.md#poc-08-fixed-and-recursive-subtree-blocks)

## 7. What does each layout cost?

These structural estimates use the measured 64-bit hosts. Add the following overheads to the key payload of 4 or 8 bytes per key. They exclude allocator rounding, query traces and temporary construction storage.

| Layout | Additional retained storage |
| --- | --- |
| Owned sorted array, either binary search | 24 bytes |
| Aligned Eytzinger, with or without prefetch | 176 bytes |
| Packed scalar, NEON or AVX | 48 bytes plus at most width minus one unused keys |
| Stored first-child control | Packed tree plus 32 bytes and 8 bytes per node |
| Level directory | 48 bytes plus 24 bytes per populated level |
| Mapped breadth-first, fixed or recursive | 64 bytes plus 4 bytes per node, 2.5 MB of offsets at 10M keys and width 16 |
| Mapped binary vEB | 64 bytes plus 4 bytes per key |
| Sorted leaves | One separator per nonfinal 16-key block, approximately 6.25% extra payload, plus slice headers |

The packed layout at width 16 retained 40,000,048 or 80,000,048 bytes at 10M keys. In the scan experiment, packed construction took 4.974 and 6.304 ms, including sorted-input validation. Sorted leaves took 2.195 and 4.864 ms assuming validated input. Remapping temporarily retains a source tree. [Packed measurements](https://github.com/itsmontoya/simdtree/blob/bcde1f3d554de82f74171bb6b24b8a88aab65a34/BENCHMARKS.md#poc-04-scalar-multiway-tree), [mapping costs](https://github.com/itsmontoya/simdtree/blob/bcde1f3d554de82f74171bb6b24b8a88aab65a34/BENCHMARKS.md#poc-08-fixed-and-recursive-subtree-blocks), [leaf measurements](https://github.com/itsmontoya/simdtree/blob/bcde1f3d554de82f74171bb6b24b8a88aab65a34/BENCHMARKS.md#poc-11-ordered-access)

## 8. Which layout wins beyond cache?

At 100M sparse keys, a ten-repeat M3 run with 524,288 mixed queries measured 458.1 and 521.0 ns/query for standard binary search. Width-32 NEON gave the lowest 32-bit median in that initial selection at 216.6 ns. Including the matching linear width-32 tree changed the decision. In the second run linear search took 203.0 and 258.8 ns versus 215.2 and 310.6 ns for NEON, and 221.6 and 282.9 ns for prefetched Eytzinger. Linear search cut time by about 8% against Eytzinger for each type, below the 20% target. Width-16 linear search for 64-bit keys was similarly competitive at 258.1 ns in the first run. [Large run](benchmarks/poc-12/large/benchstat.txt), [matched width 32](benchmarks/poc-12/matched/benchstat.txt)

At 10M keys the payload alone exceeded the M3's reported 16 MiB performance-level L2. Fused NEON and linear scalar led chained 32- and 64-bit searches respectively in the sparse width sweep. Prefetched Eytzinger led independent point queries at 60.84 and 73.64 ns/query. On the clustered holdout, linear scalar led the packed chained results for both widths. The Xeon sweep favored AVX-512 and included unprefetched Go Eytzinger. Hardware counters were unavailable, so the evidence establishes timing and structural depth only. [M3 widths](benchmarks/poc-06/sweep/benchstat.txt), [clustered data](benchmarks/poc-07/holdout/benchstat.txt)

## 9. How do latency and throughput differ?

Interleaving delayed a single query. At batch 32 on the M3, the hybrid 32-bit search took 1.67 μs per batch or 52.23 ns/query. The 64-bit interleaved NEON variant took 2.47 μs or 77.07 ns/query. These lowered time per query by 20% and 24% versus the corresponding prefetched Eytzinger batches. In a separate four-reader point comparison, prefetched Eytzinger led at 57.04M and 40.28M lookups/s. [Batch and reader trials](https://github.com/itsmontoya/simdtree/blob/bcde1f3d554de82f74171bb6b24b8a88aab65a34/BENCHMARKS.md#poc-10-interleaved-batches-and-concurrent-readers)

## 10. Can the design support mutation?

The comparison kernels can transfer to a mutable index. The packed geometry makes insertion expensive because changing one subtree's size can move separators elsewhere. A future design could put spare capacity in sorted leaves and use one reference per sibling group, then measure split costs, occupancy and extra loads. The immutable index remains the control. [Mutable precedents](RESEARCH.md#css-tree-and-csb-tree)

## 11. Which ideas should be dropped?

Drop the widest-node heuristic, power-of-two fanout as a default, stored first-child indices, variable schedules and mapped recursion from the recommended lookup path. Keep the benchmark controls for reproduction. Natural alignment already matched explicit 128-byte placement in the measured large slabs. A deliberate 64-byte offset at 128-byte stride increased latency by 36–47%, so verify alignment on each host. [Controlled comparisons](https://github.com/itsmontoya/simdtree/blob/bcde1f3d554de82f74171bb6b24b8a88aab65a34/BENCHMARKS.md#matched-controls)

## 12. What should the next phase prioritize?

First test split accumulators inside the fused loop. The isolated 512-byte slot kernel improved by 41–42%, and end-to-end benefit is still open. Repeat on physical x64 hardware with a prefetched Eytzinger control and hardware counters, then measure how changes in query distribution alter the preferred kernel. For scan-heavy callers, evaluate a separate sorted-leaf design. It reduced 1,024-key scan medians from 2,145.5 to 277.9 ns and 2,227.5 to 618.9 ns on the M3, at a cost in retained memory and point lookup time. [Reduction experiment](benchmarks/poc-06/reduction/benchstat.txt), [ordered trials](https://github.com/itsmontoya/simdtree/blob/bcde1f3d554de82f74171bb6b24b8a88aab65a34/BENCHMARKS.md#poc-11-ordered-access)

## Reproduction and validation

Use the [README](README.md#validation-and-benchmarks) for a short run and the [benchmark log](BENCHMARKS.md) for full commands, environment records and raw output. Native differential checks include both unsigned key domains, maximum values, incomplete nodes, protected page boundaries and concurrent reads. Point lookup measurements reported zero allocations. The public tree provides ordered iteration and a bounded scan into caller-owned storage. The interleaved, blocked and sampled-leaf designs remain benchmark experiments.
