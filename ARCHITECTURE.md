# Immutable KV architecture

The [public tree](tree.go) stores each entry once in two equal-length slices. The key and its value occupy the same physical position. This makes the keys contiguous within a node and avoids storing pointers or sorted ranks for each entry.

## Building the index

Construction checks lengths and strict key order, then walks the target layout in sorted order. A [layout helper](utils.go) identifies each run's physical index, source rank and length. It copies leaf runs in bulk and places separators between child subtrees. Input slices can be reused after construction. Go assignment semantics apply to the values, including any nested references.

For N entries, the tree contains ceil(N / 32) nodes in breadth-first order. Only the last node can be partial. There are no unused lanes at the end. Construction takes linear time with recursion proportional to tree height. Array storage is N times the sum of the key and value sizes, before allocator rounding and data referenced by values.

## Search and iteration

Node i begins at slot 32 × i. The number of live keys below a query selects slot s. The child index is 33 × i + 1 + s. A live key in slot s becomes the current lower-bound candidate. Equality finishes immediately. Otherwise the candidate survives while the search examines the selected child. A missing child ends the search.

The [node search](internal/node) counts unsigned comparisons in NEON vectors on ARM64, with scalar handling of trailing lanes. Other architectures and builds using `-tags purego` use Go binary search. Guard-page tests exercise loads at the end of a readable page.

The search returns a physical index. `Get` checks equality before reading the value. `LowerBound` accepts a larger key for a gap query. Both return values by copy. `From` descends to the starting position, then visits qualifying subtrees in order and stops as soon as the caller breaks.

## Design history

The [prior art review](RESEARCH.md) describes the layout research. [Historical set experiments](https://github.com/itsmontoya/simdtree/blob/bcde1f3d554de82f74171bb6b24b8a88aab65a34/EXPERIMENTS.md) and [earlier benchmark methods](https://github.com/itsmontoya/simdtree/blob/bcde1f3d554de82f74171bb6b24b8a88aab65a34/BENCHMARKS.md) describe the earlier prototypes. Their raw measurements remain under `benchmarks/poc-01` through `benchmarks/poc-15`. The current [KV measurements](BENCHMARKS.md) use the public API.
