# SIMDTree

SIMDTree is an experimental immutable search index for Go. It stores unsigned keys in contiguous breadth-first nodes and calculates child locations from separator positions. ARM64 uses NEON. AMD64 uses AVX2 or AVX-512F when the host supports the kernel and the configured node holds at least one full vector. Other configurations and `-tags=purego` use the portable Go traversal.

## Usage

Use Go 1.24 or later. Construct a tree from strictly increasing `uint32` or `uint64` keys. Named types with either underlying type also work. The tree owns the indexed keys and supports concurrent reads.

```go
package main

import (
	"fmt"
	"log"

	"github.com/itsmontoya/simdtree"
)

func main() {
	keys := []uint32{2, 5, 8, 13, 21}
	tree, err := simdtree.NewTree(keys, 4)
	if err != nil {
		log.Fatal(err)
	}

	value, ok := tree.LowerBound(9)
	fmt.Println(value, ok)        // 13 true
	fmt.Println(tree.Contains(8)) // true

	for key := range tree.From(6) {
		if key > 13 {
			break
		}
		fmt.Println(key) // 8, then 13
	}
}
```

The second constructor argument is the number of separators per node. It accepts widths from 1 through 128. The `LowerBound` boolean reports whether a stored key exists at or above the query. `LowerBoundScalar` exposes the portable traversal for direct comparison on the same index. `Stats` reports depth, live and allocated lanes, and structural retained bytes.

`tree.All()` visits every key once in ascending order. `tree.From(start)` seeks to the first key greater than or equal to `start` and then walks the remaining keys in order. Both iterators stop when the caller breaks out of the loop. For bounded reads, `count := tree.Scan(start, dst)` fills `dst[:count]` with up to `len(dst)` keys.

## Choosing a width

Start with 16 separators and measure on your target CPU. In the Apple M3 sweep on 10 million sparse keys, 16 and 32 separators performed similarly for dependency-chained `uint32` NEON lookups. Linear scalar search at width 16 led for `uint64`. To reproduce that scalar strategy, build with `-tags=simdtree_linear` and call `LowerBoundScalar`. The default scalar strategy uses binary search within each node.

## Benchmarks at 100 million keys

These measurements used sparse keys on an Apple M3 with Go 1.27.2. The Go map led exact membership. SIMDTree had the lowest lower-bound latency among the ordered indexes and used the least memory per key.

### Reads

Median nanoseconds per query over 10 runs of 65,536 dependent queries on a single reader. Each run reused the same warmed sequence of 50% hits and 50% gaps between keys. A lower-bound query in a gap returns the next key. Go maps lack this ordered operation.

| Index | Exact uint32 | Exact uint64 | Lower bound uint32 | Lower bound uint64 |
|---|---:|---:|---:|---:|
| SIMDTree NEON, width 16 | 166.45 | 282.75 | 207.95 | 298.40 |
| SIMDTree linear scalar, width 32 | 211.20 | 268.70 | 187.45 | 241.60 |
| Go map | 89.49 | 94.43 | — | — |
| Google B-tree | 633.50 | 688.50 | 650.10 | 701.55 |
| B+ tree | 631.40 | 807.80 | 715.80 | 967.45 |

Query reuse affected the ranking. With 524,288 queries, width-32 linear scalar led the tested SIMDTree variants for exact membership on both key types.

### Writes and memory

**SIMDTree is immutable.** Changing the key set requires building a new tree. The write benchmark measures one complete build from already sorted keys, excluding sorting. SIMDTree validates and bulk loads the keys. The pre-sized map and mutable trees insert them individually. These times cover the entire build and cannot predict single-key update latency.

| Index | Build uint32 | Build uint64 | Retained bytes/uint32 key | Retained bytes/uint64 key |
|---|---:|---:|---:|---:|
| SIMDTree, width 32 | 0.047 s | 0.072 s | 4.00 | 8.00 |
| Go map | 5.19 s | 5.57 s | 12.47 | 24.21 |
| Google B-tree | 8.14 s | 7.79 s | 10.84 | 19.10 |
| B+ tree | 14.05 s | 14.47 s | 47.87 | 56.13 |

Retained heap excludes the input slice. The host compressed memory during the largest `uint64` B+ tree read test. See the [full comparison](BENCHMARKS.md#poc-13-native-map-b-tree-and-b-tree) for smaller datasets, four-reader throughput, scans and reproduction commands, or inspect the [raw reads](benchmarks/poc-13/large/bench.txt) and [builds](benchmarks/poc-13/large-build/bench.txt).

## Running tests and benchmarks

Run from the repository root. The sample comparison selects the standard library, linear scalar tree, and available width-16 SIMD implementation.

```sh
go test ./...
go test -tags purego ./...
GOMAXPROCS=1 go test ./internal/bench -run '^$' -tags simdtree_linear \
  -bench '^BenchmarkSearch$/./././././^impl=(stdlib|(scalar|neon|avx2|avx512)-w16)$' \
  -benchmem -count=10 -benchtime=20ms -args -sizes=1000000 \
  -modes=point,chained -distributions=sparse -queries=131072
```

The [architecture review](EXPERIMENTS.md) summarizes the tradeoffs, including the 100M-key M3 trial where width-32 linear scalar search led both key types in the matched comparison. See the [implementation](ARCHITECTURE.md), [benchmark protocol and raw results](BENCHMARKS.md), and [prior art](RESEARCH.md) for details.
