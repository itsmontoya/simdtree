package bench

import (
	"fmt"
	"slices"
	"testing"
)

func Test_branchless_lowerBound(t *testing.T) {
	t.Run("uint32", testBranchlessBoundaries[uint32])
	t.Run("uint64", testBranchlessBoundaries[uint64])
}

func testBranchlessBoundaries[K key](t *testing.T) {
	var (
		maxKey = ^K(0)
		sign   = maxKey/2 + 1
		cases  = []struct {
			name string
			keys []K
		}{
			{name: "empty"},
			{name: "single", keys: []K{sign}},
			{name: "single maximum", keys: []K{maxKey}},
			{name: "even", keys: []K{0, 2, sign, maxKey}},
			{name: "odd", keys: []K{1, 4, sign - 1, sign + 1, maxKey - 1}},
		}
	)

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var idx = newBranchless(c.keys)
			for _, query := range []K{0, 1, 2, 3, 4, 5, sign - 1, sign, sign + 1, maxKey - 1, maxKey} {
				checkBranchlessRank(t, idx, c.keys, query)
			}
		})
	}
}

func Test_branchless_differential(t *testing.T) {
	t.Run("uint32", testBranchlessRandom[uint32])
	t.Run("uint64", testBranchlessRandom[uint64])
}

func testBranchlessRandom[K key](t *testing.T) {
	var rng = seededRand(8731)
	for _, size := range []int{2, 3, 6, 7, 8, 9, 31, 32, 33, 1000, 4097} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			var keys = make([]K, size)
			for i := range keys {
				keys[i] = K(rng.Uint64())
			}

			slices.Sort(keys)
			keys = slices.Compact(keys)
			var idx = newBranchless(keys)
			for _, key := range keys {
				checkBranchlessRank(t, idx, keys, key)
				checkBranchlessRank(t, idx, keys, key+1)
				checkBranchlessRank(t, idx, keys, K(rng.Uint64()))
			}
		})
	}
}

func checkBranchlessRank[K key](t *testing.T, idx *branchless[K], keys []K, query K) {
	t.Helper()
	var want, _ = slices.BinarySearch(keys, query)
	if got := idx.lowerBoundRank(query); got != want {
		t.Fatalf("len=%d query=%d: got rank %d, want %d", len(keys), query, got, want)
	}

	var value, ok = idx.lowerBound(query)
	if want == len(keys) {
		if ok || value != 0 {
			t.Fatalf("query=%d: got (%d, %t), want (0, false)", query, value, ok)
		}
		return
	}

	if !ok || value != keys[want] {
		t.Fatalf("query=%d: got (%d, %t), want (%d, true)", query, value, ok, keys[want])
	}
}

func Test_branchless_lookupAllocations(t *testing.T) {
	t.Run("uint32", testBranchlessAllocations[uint32])
	t.Run("uint64", testBranchlessAllocations[uint64])
}

func testBranchlessAllocations[K key](t *testing.T) {
	var (
		idx   = newBranchless([]K{1, 3, 5, 7, 9})
		value K
		ok    bool
	)

	var allocs = testing.AllocsPerRun(1000, func() {
		value, ok = idx.lowerBound(6)
	})
	if allocs != 0 || !ok || value != 7 {
		t.Fatalf("got (%d, %t) with %g allocations per lookup", value, ok, allocs)
	}
}
