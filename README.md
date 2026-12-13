# SIMDTree

SIMDTree is an immutable, in-memory key-value index for Go 1.24 and later. Build it once from sorted keys, then use it for exact lookups, lower bounds and ordered iteration. The tree stores keys and values in separate arrays so it can search keys without reading every candidate value.

[Usage](#usage) · [Benchmarks](#benchmarks) · [Architecture](ARCHITECTURE.md) · [Migration](#migration)

## Usage

```go
package main

import (
	"fmt"
	"log"

	"github.com/itsmontoya/simdtree"
)

func main() {
	keys := []uint64{10, 20, 30}
	values := []string{"ten", "twenty", "thirty"}
	index, err := simdtree.NewTree(keys, values)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(index.Len())          // 3
	fmt.Println(index.Get(20))        // twenty true
	fmt.Println(index.LowerBound(15)) // 20 twenty true
	for key, value := range index.From(15) {
		fmt.Println(key, value) // 20 twenty, then 30 thirty
	}
}
```

Keys must be strictly increasing `uint32` or `uint64` values, including named types with either underlying type. Values may have any Go type. The constructor returns `ErrMismatchedLengths` for unequal slice lengths and `ErrUnsortedKeys` for duplicate or descending keys. Empty input and the zero value of `Tree[K, V]` both represent an empty index.

- `Get` returns the value and a presence flag. A stored zero value or nil still returns true.
- `LowerBound` returns the first key at or above the query, its value and a presence flag. Above the maximum it returns zero values and false.
- `From` starts at that same lower bound. Use `From(0)` to visit every entry or break early to limit a scan.

Construction copies the input slices. Values are shallow copies, so pointers, slices and maps can still refer to shared data. Readers can share the tree concurrently. Synchronize any changes to referenced data separately. To add, remove or replace entries, build a new index.

## Migration

This release removes the set-only constructors and the `immutable` and `mutable` subpackages. Import the module root and replace `NewTree(keys, width)` with `NewTree(keys, values)`. The type is now `Tree[K, V]`. Use the boolean from `Get` for membership. Node width is fixed at 32. There are no in-place writes or on-disk storage.

## Benchmarks

Apple M3, Go 1.27.2, one goroutine, 262,144 `uint64` keys with 64-byte values. Each figure is the median of ten samples. The lookup workload uses independent queries with 50% hits. A scan includes the seek and 16 entries. Build time starts with sorted input and excludes sorting.

| Index | Exact lookup | Scan 16 | Build | Retained bytes/entry |
|---|---:|---:|---:|---:|
| SIMDTree | 76.46 ns | 216.25 ns | 0.86 ms | 72.00 |
| Sorted slices | 92.95 ns | 251.35 ns | 0.44 ms | 72.00 |
| Go map | 39.28 ns | — | 8.06 ms | 160.10 |
| External B+ tree | 75.90 ns | 355.30 ns | 29.69 ms | 120.10 |

The pre-sized map led mixed exact lookups. SIMDTree used the same retained heap as sorted slices and had the lowest median 16-entry scan time in this comparison. All measured exact lookups allocated zero bytes. The scan benchmark includes iterator adapter allocations.

### Exact lookup time by value size

| Value bytes | Tree uint32 | Map uint32 | Tree uint64 | Map uint64 |
|---:|---:|---:|---:|---:|
| 8 | 56.86 ns | 16.40 ns | 74.50 ns | 17.29 ns |
| 16 | 58.44 ns | 22.18 ns | 72.31 ns | 22.98 ns |
| 32 | 57.41 ns | 28.57 ns | 73.82 ns | 30.67 ns |
| 64 | 60.81 ns | 34.58 ns | 76.46 ns | 39.28 ns |
| 128 | 71.63 ns | 48.65 ns | 85.97 ns | 53.47 ns |
| 256 | 91.63 ns | 90.72 ns | 117.25 ns | 90.97 ns |

See the [full comparisons and reproduction commands](BENCHMARKS.md) and [raw measurements](benchmarks/poc-16). ARM64 uses NEON for node search. Other targets and `-tags purego` use portable binary search.

## Validation

```sh
go test ./...
go test -race ./...
go test -tags purego ./...
go vet ./...
go test -run '^ExampleTree$' -v .
```
