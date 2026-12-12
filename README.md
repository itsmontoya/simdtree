# SIMDTree

SIMDTree is an experimental immutable search index for Go. It stores unsigned keys in contiguous breadth-first nodes and calculates child locations from separator positions. ARM64 uses NEON. AMD64 uses AVX2 or AVX-512F when the host supports the kernel and the configured node holds at least one full vector. Other configurations and `-tags=purego` use the portable Go traversal.

Construct a tree from strictly increasing `uint32` or `uint64` keys. Named types with either underlying type also work. The tree owns the indexed keys and supports concurrent reads.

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
	fmt.Println(value, ok)       // 13 true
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

See the [architecture](ARCHITECTURE.md), [benchmark protocol and results](BENCHMARKS.md), and [research review](RESEARCH.md).
