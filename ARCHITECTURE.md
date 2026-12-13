# Architecture plan

This is the POC-00 design. Implementation choices remain hypotheses until the corresponding correctness and performance gates in the roadmap are complete. The [prior-art review](RESEARCH.md) covers the closest published designs. The [benchmark protocol](BENCHMARKS.md) defines the comparisons.

## Index contract

Construction accepts strictly increasing `uint32` or `uint64` keys in unsigned order. Report duplicate or descending input and take ownership of the indexed data by storing it independently of the caller's slice. An empty input is valid. The constructed index is immutable and safe for concurrent reads.

Point lookup returns the least stored key greater than or equal to the query and a boolean indicating whether that key exists. Exact lookup succeeds if that key equals the query. A query above the maximum returns `ok == false`. The boolean distinguishes an absent key from any valid key, including zero and `MaxUint`. Ordered iteration yields each key once, accepts early termination, and supports starting at a lower bound for range scans. The initial point API returns keys. Measure rank-returning variants separately if they become useful, since rank recovery adds work to permuted layouts.

## Homogeneous breadth-first tree

Start with an all-key layout so that breadth-first shape, wide branching, and SIMD can be measured independently of leaf sampling. Fill logical nodes in breadth-first order, with an incomplete suffix in the last node. Assign the sorted input to the occupied slots in an in-order walk of that shape. Keep one contiguous typed key array. A node's key offset is `node * stride`, where the stride is the number of allocated key lanes per node. For `width` logical separators, the children use `node * (width + 1) + 1 + slot`. Stop when the child lies outside the allocated prefix. Check sizes and arithmetic bounds during construction or before computing a child address.

Select the child by counting the live separators strictly less than the query. If the slot has a live separator, its key is the best lower-bound candidate so far. Its left child can contain a smaller valid candidate. If the slot is past the live separators, continue with the previous candidate. An exact separator match may return immediately if the same early exit is used for the equivalent scalar and SIMD comparison. With this traversal, a maximum-valued lane may fill unused storage because it can never contribute to a strict-less count for an unsigned query. Candidate validity still uses the live length. Load complete vectors only from allocated storage and use a bounded scalar tail where the chosen stride has no vector padding.

For `N > 0`, the packed layout has `ceil(N / width)` nodes and at most `width - 1` unused lanes. A stride padded to a SIMD boundary increases that overhead by the stride minus the width for every node. Record those costs, any base alignment slack, the node stride, and the fraction of allocated separator lanes occupied. Verify the actual allocation address and stride. A base aligned to 128 bytes still places successive nodes at different offsets when the stride is smaller than 128 bytes.

The first scalar control will use the same geometry and lower-bound semantics as SIMD. Compare a straightforward in-node search with an optimized scalar slot selection where the cost warrants it. The sorted and Eytzinger controls also return the lower-bound key. For Eytzinger, use an in-order build into a complete binary heap, a branch-minimized descent, and an aligned, guarded prefetch variant. Inspect compiler output for conditional branches and bounds checks in hot loops.

The POC-04 scalar implementation accepts 1–128 separators per node and uses the separator width as the storage stride. It validates the input in one pass and fills full or partial leaves with contiguous copies during construction. The default scalar build uses binary search over each node's live lanes. Matched test builds also use linear selection or an unsigned-borrow search. An equal separator finishes the lookup immediately. The node array uses natural Go alignment and includes at most one padded node. The tree reports its allocated key bytes and fixed header through `Stats`. Ordered iteration is a later phase.

## SIMD kernels

Select an available kernel once per index or benchmark invocation. Keep the portable scalar path runnable on every supported build. Begin on ARM64 with NEON lane-wise unsigned comparison. Reduce the all-ones masks to a lane count, then compare horizontal reduction, mask extraction, and combining several groups before extracting a result. A 128-bit vector holds four `uint32` or two `uint64` separators. Measure a per-node call against a fused traversal when profiling suggests call overhead is material. Go 1.27's opt-in `simd/archsimd` is a candidate for this comparison if it emits the intended instructions. Keep the default and pure-Go builds independent of the experiment. [Go architecture-specific SIMD](https://go.dev/blog/archsimd)

On AMD64, test AVX2 with sign-bit bias on both operands to map unsigned order to signed vector comparisons. Compare a lane mask and population count with first-transition detection for sorted separators. Runtime dispatch must consider CPU support and OS-enabled vector state, including any features required by the chosen reduction. AVX-512 can compare unsigned lanes directly into a mask when the required extensions are available. Keep native execution, cross-compilation, and emulation records distinct. [Intel architecture manuals](https://www.intel.com/content/www/us/en/developer/articles/technical/intel-sdm.html)

Sweep 16, 32, 64, 128, 256, and 512 bytes of separators for both key types. Test logical fanouts 8, 16, 32, and 64 separately with their physical byte strides reported. Compare natural alignment with verified 64- and 128-byte base alignment. Use the same buffer format when isolating a kernel change. Compare pointer loads and arithmetic addressing at matching node widths if the comparison can account for extra pointer storage and allocation locality.

## Layout experiments

**Heterogeneous breadth-first.** Store level bases, widths, and node counts, with no child table. Within a level, use `child = nodeWithinLevel * fanoutAtLevel + slot`. Populate a left-packed prefix at the bottom. Compare constant, increasing, and decreasing widths on the same workloads. Record metadata bytes, instructions where supported, node visits, and padding. Fit an upper-level schedule on the exploratory workload and check it on separate sizes and query seeds.

**Fixed and recursive blocking.** Keep the same logical tree shape where possible. Compare breadth-first against fixed-height packs and recursively split top and bottom subtrees. Use a conventional binary van Emde Boas layout as a locality control. Account for block base arithmetic and any remapping table in both timings and memory. A hierarchy of lanes, groups, and levels is physical locality only when the corresponding keys share address ranges. Morton order is relevant as an analogy for recursive grouping. A one-dimensional comparison index gains nothing merely from adding spatial coordinates.

**Batching and leaves.** Establish single-query results first. Compare independent scalar and SIMD requests with interleaved query states at several batch sizes. Report lookup time and batch completion time. Then compare all-key in-order walks with a hierarchy over contiguous sorted leaf blocks. Store a maximum from each nonfinal child interval and select using strict less-than so a boundary key is found in its owning interval. Measure separator duplication, point lookup, and scan throughput for equal result lengths.

## Evidence expected from the design

Depth and padding are properties of a layout. Actual cache misses, TLB misses, and the latency effect of reducing depth need measurement. The experiments evaluate locality and instruction cost together while holding the query sequence stable. A design can remain in the experimental benchmarks for reproduction even if the final recommended index uses a simpler configuration.
