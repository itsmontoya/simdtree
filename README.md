# SIMDTree

SIMDTree provides two experimental ordered sets for Go 1.24 and later. Both support `uint32`, `uint64` and named types with those underlying types.

**Benchmarks** · [Mutable sets](#mutable-reads-and-writes-at-1-million-keys) · [Immutable sets](#immutable-benchmarks-at-100-million-keys) · [Experimental key-value index](#experimental-key-value-benchmarks)

| Package | Choose it when | Construction |
|---|---|---|
| [immutable](immutable) | Keys are known up front and read speed or memory use matters | `immutable.NewTree(sorted, width)` |
| [mutable](mutable) | Keys arrive or disappear while the index is in use | `mutable.NewTree[uint64](width)` |

Both provide `Len`, `Contains`, `LowerBound`, `All`, `From` and `Scan`. The original root import remains compatible with the immutable API.

## Usage

```go
package main

import (
	"fmt"
	"log"

	"github.com/itsmontoya/simdtree/immutable"
	"github.com/itsmontoya/simdtree/mutable"
)

func main() {
	keys := []uint32{2, 5, 8, 13, 21}
	tree, err := immutable.NewTree(keys, 4)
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

	live, err := mutable.NewTree[uint32](32)
	if err != nil {
		log.Fatal(err)
	}
	live.Insert(8)
	live.Insert(13)
	live.Delete(8)
	fmt.Println(live.LowerBound(8)) // 13 true
}
```

Both constructors accept widths from 1 through 128. The immutable tree copies strictly increasing keys into packed nodes. Its width counts separators per node. The mutable tree starts empty and stores up to that many keys per leaf. Its zero value uses width 32. `Insert` and `Delete` return true when the set changes.

Both support concurrent readers. Give writes exclusive access to the mutable tree. Finish iteration before modifying it, and avoid copying a mutable tree after first use.

The `LowerBound` boolean reports whether a stored key exists at or above the query. On the immutable tree, `LowerBoundScalar` exposes the portable traversal for direct comparison on the same index. `Stats` reports depth, live and allocated lanes, and structural retained bytes.

`tree.All()` visits every key once in ascending order. `tree.From(start)` seeks to the first key greater than or equal to `start` and then walks the remaining keys in order. Both iterators stop when the caller breaks out of the loop. For bounded reads, `count := tree.Scan(start, dst)` fills `dst[:count]` with up to `len(dst)` keys.

### Experimental KV usage

**Repository only.** Go restricts imports of [internal/kv](internal/kv) to this module's package tree. The index is immutable. Supply strictly increasing `uint32` or `uint64` keys and an equal number of values in matching order. To change entries, build a new index.

```go
keys := []uint64{10, 20, 30}
values := []string{"ten", "twenty", "thirty"}
index, err := kv.NewTree(keys, values)
if err != nil {
	panic(err)
}

fmt.Println(index.Get(20))        // twenty true
fmt.Println(index.LowerBound(15)) // 20 twenty true
for key, value := range index.From(15) {
	fmt.Println(key, value) // 20 twenty, then 30 thirty
}
```

`Get` returns the value and a presence flag. A missing key returns the value type's zero value and false. `LowerBound` and `From` start at the first key greater than or equal to the query.

Run the [complete example](internal/kv/example_test.go) from the repository root with `go test ./internal/kv -run '^ExampleTree$' -v`.

## Mutable reads and writes at 1 million keys

Median nanoseconds per key over ten runs on Apple M3, Go 1.27.2, one goroutine. Reads used 65,536 dependent queries with equal hits and misses. Each write run inserted 65,536 distinct keys into random gaps in a sorted set of one million even keys, or deleted those additional keys from a freshly prepared set. The map was pre-sized.

| Index | Exact uint32 | Exact uint64 | Insert uint32 | Insert uint64 | Delete uint32 | Delete uint64 |
|---|---:|---:|---:|---:|---:|---:|
| Mutable width 32 | 112.55 | 190.60 | 170.00 | 208.50 | 102.50 | 171.50 |
| Immutable width 32 | 56.73 | 73.59 | — | — | — | — |
| Go map | 23.75 | 21.05 | 17.24 | 36.08 | 21.19 | 41.74 |
| Google B-tree | 142.85 | 175.35 | 172.50 | 225.95 | 151.60 | 184.65 |
| External B+ tree | 127.65 | 172.30 | 235.55 | 262.30 | 199.55 | 237.75 |

On sorted input, the mutable tree retained about 15.07 bytes per `uint32` and 24.67 per `uint64`. The immutable tree used 4.01 and 8.00 respectively. See the [benchmark details](BENCHMARKS.md#poc-14-mutable-and-immutable-trees) for variability, allocation costs and reproduction.

## Choosing an immutable width

Start with 16 separators and measure on your target CPU. In the Apple M3 sweep on 10 million sparse keys, 16 and 32 separators performed similarly for dependency-chained `uint32` NEON lookups. Linear scalar search at width 16 led for `uint64`. To reproduce that scalar strategy, build with `-tags=simdtree_linear` and call `LowerBoundScalar`. The default scalar strategy uses binary search within each node.

## Immutable benchmarks at 100 million keys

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

### Bulk builds and memory

Changing the key set of an immutable index requires building a new tree. The write benchmark measures one complete build from already sorted keys, excluding sorting. SIMDTree validates and bulk loads the keys. The pre-sized map and mutable trees insert them individually. These times cover the entire build and cannot predict single-key update latency.

| Index | Build uint32 | Build uint64 | Retained bytes/uint32 key | Retained bytes/uint64 key |
|---|---:|---:|---:|---:|
| SIMDTree, width 32 | 0.047 s | 0.072 s | 4.00 | 8.00 |
| Go map | 5.19 s | 5.57 s | 12.47 | 24.21 |
| Google B-tree | 8.14 s | 7.79 s | 10.84 | 19.10 |
| B+ tree | 14.05 s | 14.47 s | 47.87 | 56.13 |

Retained heap excludes the input slice. The host compressed memory during the largest `uint64` B+ tree read test. See the [full comparison](BENCHMARKS.md#poc-13-native-map-b-tree-and-b-tree) for smaller datasets, four-reader throughput, scans and reproduction commands, or inspect the [raw reads](benchmarks/poc-13/large/bench.txt) and [builds](benchmarks/poc-13/large-build/bench.txt).

## Experimental key-value benchmarks

The key-value index is an internal experiment. Both public packages remain ordered sets. These results are medians of ten runs on an Apple M3 with Go 1.27.2, one goroutine and 262,144 entries. Exact lookups returned values by copy and used independent queries with 50% hits.

### Comparing layouts with 64-byte values

This comparison uses `uint64` keys. The split tree stores keys and values in separate arrays. Build time covers the full index from sorted input. Scan time includes the seek and 16 entries. A dash means the benchmark did not measure a scan for that layout.

| Index | Exact lookup | Scan 16 | Build | Retained bytes/entry |
|---|---:|---:|---:|---:|
| Split KV tree | 76.48 ns | 209.05 ns | 0.91 ms | 72.00 |
| Inline KV tree | 118.90 ns | — | 1.14 ms | 72.00 |
| Indirect KV tree | 81.88 ns | — | 6.28 ms | 80.00 |
| Sorted slices | 93.78 ns | 236.65 ns | 0.54 ms | 72.00 |
| Go map | 36.50 ns | — | 7.97 ms | 160.10 |
| External B+ tree | 75.82 ns | 363.00 ns | 30.03 ms | 120.10 |

### Exact lookup time by value size

| Value bytes | Split uint32 | Map uint32 | Split uint64 | Map uint64 |
|---:|---:|---:|---:|---:|
| 8 | 57.00 ns | 16.00 ns | 71.79 ns | 16.28 ns |
| 16 | 57.65 ns | 22.30 ns | 74.11 ns | 22.52 ns |
| 32 | 57.55 ns | 27.72 ns | 71.81 ns | 29.31 ns |
| 64 | 62.17 ns | 36.72 ns | 76.48 ns | 36.50 ns |
| 128 | 72.08 ns | 45.83 ns | 88.00 ns | 51.41 ns |
| 256 | 88.06 ns | 86.20 ns | 110.90 ns | 96.92 ns |

Go maps had the lowest median mixed lookup time at every tested size. The split tree scanned 16 entries faster than sorted slices with 8- and 64-byte values. At 256 bytes the scan times were effectively tied. See the [full results and reproduction commands](BENCHMARKS.md#poc-15-immutable-kv) or [raw runs and benchstat summaries](benchmarks/poc-15).

## Running tests and benchmarks

Run from the repository root. These commands test both packages and benchmark the width-32 mutable tree at one million keys. For inserts and deletes, read `ns/key` because `ns/op` measures a batch of 65,536 updates.

```sh
go test ./...
go test -tags purego ./...
GOMAXPROCS=1 go test ./internal/bench -run '^$' -benchmem -count=10 \
  -bench '^BenchmarkCompetitive$/./././^impl=mutable-w32$' -benchtime=65536x \
  -args -sizes=1000000 -distributions=sparse -queries=65536 -patterns=mixed -modes=chained,scan-short
GOMAXPROCS=1 go test ./internal/bench -run '^$' -benchmem -count=10 \
  -bench '^BenchmarkUpdates$/././^impl=mutable-w32$' -benchtime=1x
```

Compare the immutable tree with the standard library using the linear scalar and available width-16 SIMD implementations.

```sh
GOMAXPROCS=1 go test ./internal/bench -run '^$' -tags simdtree_linear \
  -bench '^BenchmarkSearch$/./././././^impl=(stdlib|(scalar|neon|avx2|avx512)-w16)$' \
  -benchmem -count=10 -benchtime=20ms -args -sizes=1000000 \
  -modes=point,chained -distributions=sparse -queries=131072
```

The [architecture review](EXPERIMENTS.md) summarizes the tradeoffs, including the 100M-key M3 trial where width-32 linear scalar search led both key types in the matched comparison. See the [implementation](ARCHITECTURE.md), [benchmark protocol and raw results](BENCHMARKS.md), and [prior art](RESEARCH.md) for details.
