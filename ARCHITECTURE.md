# Architecture

The `immutable` index stores every input key once in a breadth-first multiway tree. Scalar and vector searches share the same layout. The [experiments](EXPERIMENTS.md) compare it with alternative layouts and the [research review](RESEARCH.md) describes its precedents.

The root package forwards the original API to `immutable`. Both `immutable` and `mutable` use `internal/node` for key constraints, width limits and sorted node search. Single-node searches use `internal/neon` on ARM64 or the configured scalar algorithm elsewhere. The fused NEON and AVX traversals rely on the packed layout and apply only to the immutable tree.

## Mutable B+ tree

`mutable.NewTree[K](width)` creates an empty set. Leaves store up to `width` keys and link to the next leaf for scans. A branch stores one inclusive maximum for each child. Searching for the first maximum at least as large as the query identifies the only child that can contain its lower bound. The maximum fanout is `max(3, width)` so even narrow experiments can split a branch into two branches with at least two children each.

Pages reserve one extra entry for overflow. Insertion splits an overflowing page and propagates the new sibling and updated maxima toward the root. Deletion repairs a page below half full by merging adjacent siblings or transferring a boundary entry. A root with one child collapses. All leaves stay at the same depth. A write touches one search path and at most one sibling per level. Extra capacity, duplicated maxima and pointers increase retained memory.

Readers may share a stable tree. Callers must serialize mutations against all access, including iterator callbacks. Neither copying after first use nor mutating during iteration is supported.

## Immutable index contract

`NewTree` accepts strictly increasing unsigned 32-bit or 64-bit keys and a width of 1 through 128 separators. It rejects duplicates and descending pairs with `ErrUnsortedKeys`, invalid widths with `ErrInvalidWidth` and sizes that exceed the checked allocation arithmetic with `ErrTreeTooLarge`. The tree owns its key array and supports concurrent reads. An empty input and the zero value both describe an empty index.

`LowerBound` returns the smallest stored key greater than or equal to the query, with a boolean for existence. It returns zero and false above the maximum or on an empty tree. `Contains` requires equality. Zero and the unsigned maximum are ordinary searchable keys. Results are key values, so physical positions and sorted ranks stay private.

## Homogeneous breadth-first tree

For `N` keys and width `W`, construction allocates `ceil(N / W)` nodes in one typed slice with natural Go alignment. The nodes fill a breadth-first prefix. Each node holds `W` lanes except for a possible partial final node. Construction verifies the input order, then distributes the sorted keys in an in-order walk, copying whole leaf runs. Build time is linear in the number of keys plus final padding. Construction uses stack space proportional to tree depth.

For example, with width two and sorted keys 1 through 7, the physical layout is as follows.

| Node | Live keys | Children present |
| ---: | --- | --- |
| 0 | 4, 7 | 1, 2 |
| 1 | 2, 3 | 3 |
| 2 | 5, 6 | none |
| 3 | 1 | none |

The first lane of node `i` is at `i * W`. Count its live keys strictly below the query to get slot `s`. The next child is `i * (W + 1) + 1 + s`. A live separator at `s` improves the lower-bound candidate. Equality finishes the lookup. Otherwise the selected child may contain a smaller qualifying key. If the slot falls past the live keys, the previous candidate survives. Descent stops when the child index reaches or exceeds the node count.

For a query of 6, the root supplies candidate 7 and slot 1 leads to node 2, where 6 matches. A query of 8 takes the missing right edge of the root with no candidate. Padding in the last node is filled with the maximum key. Every kernel derives validity from the live key count. Only whole vectors inside the live range are loaded, with scalar comparisons for leftover lanes.

`Stats` reports node count, depth in populated levels, separator width, live and allocated lanes, and retained structural bytes. The latter include the tree header and allocated key capacity. Final padding costs at most `W - 1` lanes. The index stores no per-node pointers or separate sorted copy.

## Immutable SIMD kernels

`LowerBoundScalar` uses binary search inside each node by default. The `simdtree_linear` build tag enables early-exit linear search. The `simdtree_branch_minimized` tag selects unsigned-borrow interval updates when linear selection is disabled. `purego` routes `LowerBound` through the scalar path. All three strategies share the same candidate and child rules. [Scalar comparison](BENCHMARKS.md#poc-04-scalar-multiway-tree)

On ARM64 the fused NEON loop broadcasts the query to four 32-bit or two 64-bit lanes. Unsigned `CMHI` yields all ones for each qualifying lane. Subtracting those masks from an accumulator counts the lanes. One horizontal reduction gives the vector portion of the slot. The loop carries the candidate between nodes. The `simdtree_neon_slot` build moves traversal back to Go, calling assembly for each node. The split-accumulator experiment measures a separate single-node kernel. [NEON comparison](BENCHMARKS.md#poc-05-arm64-neon-traversal)

On AMD64, `golang.org/x/sys/cpu` checks CPU features and OS vector-state support. Dispatch at lookup entry requires POPCNT and chooses AVX-512F for nodes of at least 64 bytes, then AVX2 for nodes of at least 32 bytes, with scalar fallback. AVX2 flips the sign bit of both operands, compares signed values and extracts one bit per lane. AVX-512F compares unsigned lanes directly into a mask. Both kernels count set bits and return the physical candidate index or the live length on a miss. Guard-page tests place the last live lane beside an inaccessible page. [AMD64 comparison](BENCHMARKS.md#poc-09-amd64)

## Immutable ordered access

`All`, `From` and `Scan` use the same in-order traversal. For a nonzero start, slot selection uses NEON on native ARM64 and a portable linear search elsewhere. The first selected subtree can straddle the start key. Every later subtree qualifies in full. The traversal visits each separator between its child intervals and propagates early termination back up the call stack. `Scan` stops as soon as the caller's buffer fills. [Ordered access](BENCHMARKS.md#poc-11-ordered-access)

## Layout experiments

The benchmark suite contains the following alternatives.

- **Sorted and Eytzinger controls.** Sorted arrays use standard or branch-minimized binary search. The one-based binary heap recovers the candidate from the last left edge. ARM64 controls prefetch a 64- or 128-byte group of descendants after checking its address.
- **Placement and addressing.** The alignment control copies the slab to a verified residue of zero or 64 modulo 128. A separate scalar control loads each first-child index from a machine-word array. [Addressing measurements](BENCHMARKS.md#matched-controls)
- **Variable levels.** Each directory entry records a base lane, width and populated node count. The last scheduled width repeats. A child at the next level uses `nodeWithinLevel * (width + 1) + slot`. The final level stores only live lanes. [Level layouts](BENCHMARKS.md#poc-07-variable-width-levels)
- **Subtree packing.** A 32-bit offset per logical node maps breadth-first indices to physical key runs. One control preserves breadth-first order, another groups two levels per block, and a third recursively splits the height. Width one provides a binary van Emde Boas control. Live lengths follow logical positions, including when a partial node moves into the middle of the array. [Blocking results](BENCHMARKS.md#poc-08-fixed-and-recursive-subtree-blocks)
- **Batches.** Up to 32 query states advance one level per pass. The hybrid compares multiple queries at the shared root and multiple separators on the divergent paths. [Batch results](BENCHMARKS.md#poc-10-interleaved-batches-and-concurrent-readers)
- **Sorted leaves.** Every nonfinal 16-key block contributes its maximum once to a directory. Every seventeenth boundary moves to the next level. Strict-less selection routes equality to the owning block. Scans then copy one continuous sorted run. [Leaf results](BENCHMARKS.md#poc-11-ordered-access)

## Experimental immutable key-value index

The private [KV experiment](internal/kv) leaves the two public sets unchanged. It fixes the width at 32 and stores keys and values in separate slices. A single in-order construction walk copies each sorted run into matching physical slots in both slices. The final node holds only live entries. The tree copies values by assignment, so a pointer or slice inside a value still refers to the original backing data.

A lower-bound search carries the best physical index seen so far. `Get` checks the candidate key for equality before fetching its value. `LowerBound` accepts the candidate in a gap, and `From` yields key-value pairs in ascending order with early termination. A missing key returns the zero value and false. A stored zero value returns true.

The fused ARM64 set kernel returns a key. A KV lookup needs its position, so this experiment uses the shared per-node search with NEON on ARM64 and portable Go elsewhere. It requires neither a second traversal nor a rank table. Public set benchmarks using fused traversal are a different workload.
