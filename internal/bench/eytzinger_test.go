package bench

import (
	"fmt"
	"slices"
	"testing"
	"unsafe"
)

func Test_eytzinger_layout(t *testing.T) {
	var keys = []uint32{1, 2, 3, 4, 5}
	var idx = newEytzinger(keys, false, 0)
	keys[0] = 99

	var want = []uint32{0, 4, 2, 5, 1, 3}
	if !slices.Equal(idx.keys, want) {
		t.Fatalf("layout %v, want %v", idx.keys, want)
	}
}

func Test_eytzinger_lowerBound(t *testing.T) {
	t.Run("uint32", testEytzinger[uint32])
	t.Run("uint64", testEytzinger[uint64])
}

func testEytzinger[K key](t *testing.T) {
	var maximum = ^K(0)
	var sign = maximum/2 + 1
	var cases = [][]K{
		nil,
		{0},
		{maximum},
		{0, sign},
		{1, 2, 3, sign - 1, sign + 1, maximum - 1},
		{0, 2, sign - 1, sign, sign + 1, maximum - 1, maximum},
	}

	var rng = seededRand(9814)
	for _, size := range []int{9, 30, 31, 32, 33, 63, 64, 65, 129, 255, 256, 287, 999, 2048} {
		var keys = make([]K, size)
		for i := range keys {
			keys[i] = K(rng.Uint64())
		}

		slices.Sort(keys)
		cases = append(cases, slices.Compact(keys))
	}

	for _, impl := range eytzingerImplementations[K]() {
		t.Run(impl.name, func(t *testing.T) {
			for _, keys := range cases {
				t.Run(fmt.Sprint(len(keys)), func(t *testing.T) {
					var candidate, err = impl.build(keys)
					if err != nil {
						t.Fatal(err)
					}
					var idx = candidate.(*eytzinger[K])
					if uintptr(unsafe.Pointer(&idx.keys[0]))%eytzingerAlignment != 0 {
						t.Fatal("heap base is not aligned to 128 bytes")
					}

					for _, query := range []K{0, 1, 2, 3, 4, sign - 1, sign, sign + 1, maximum - 1, maximum} {
						checkEytzinger(t, idx, keys, query)
					}

					for _, key := range keys {
						checkEytzinger(t, idx, keys, key)
						checkEytzinger(t, idx, keys, key+1)
						checkEytzinger(t, idx, keys, K(rng.Uint64()))
					}
				})
			}
		})
	}
}

func checkEytzinger[K key](t *testing.T, idx *eytzinger[K], keys []K, query K) {
	t.Helper()
	var rank, _ = slices.BinarySearch(keys, query)
	var exists = rank < len(keys)
	var want K
	if exists {
		want = keys[rank]
	}

	var value, ok = idx.lowerBound(query)
	if value != want || ok != exists {
		t.Fatalf("len=%d query=%d: got (%d, %t), want (%d, %t)", len(keys), query, value, ok, want, exists)
	}

	var buffer [17]K
	var length = min(len(keys)-rank, len(buffer))
	var found = idx.scan(query, buffer[:])
	if found != length || !slices.Equal(buffer[:found], keys[rank:rank+length]) {
		t.Fatalf("len=%d query=%d: scan got %v, want %v", len(keys), query, buffer[:found], keys[rank:rank+length])
	}
}

func Test_eytzinger_lookupAllocations(t *testing.T) {
	t.Run("uint32", testEytzingerAllocations[uint32])
	t.Run("uint64", testEytzingerAllocations[uint64])
}

func testEytzingerAllocations[K key](t *testing.T) {
	var keys = make([]K, 100)
	for i := range keys {
		keys[i] = K(i) * 2
	}

	for _, impl := range eytzingerImplementations[K]() {
		t.Run(impl.name, func(t *testing.T) {
			var (
				idx, err = impl.build(keys)
				value    K
				ok       bool
			)

			if err != nil {
				t.Fatal(err)
			}
			var allocs = testing.AllocsPerRun(1000, func() {
				value, ok = idx.lowerBound(45)
			})
			if allocs != 0 || !ok || value != 46 {
				t.Fatalf("lookup got (%d, %t) with %g allocations", value, ok, allocs)
			}
		})
	}
}
