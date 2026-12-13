package bench

import (
	"fmt"
	"math/bits"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/itsmontoya/simdtree/internal/avx"
	"github.com/itsmontoya/simdtree/internal/neon"
)

func searchImplementations[K key]() (variants []implementation[K]) {
	variants = append(binarySearches[K](), eytzingerImplementations[K]()...)
	variants = append(variants, implementation[K]{name: "leaf-w16", build: func(keys []K) (index[K], error) {
		return newLeafTree(keys), nil
	}})
	for _, width := range []int{2, 4, 7, 8, 15, 16, 31, 32, 63, 64, 128} {
		variants = append(variants, implementation[K]{
			name: fmt.Sprintf("scalar-w%d", width),
			build: func(keys []K) (index[K], error) {
				var idx, err = newScalarTree(keys, width)
				return idx, err
			},
		})
		var kernel = avx.Name[K](width)
		if neon.Available {
			kernel = "neon"
		}
		if kernel != "" {
			variants = append(variants, implementation[K]{
				name: fmt.Sprintf("%s-w%d", kernel, width),
				build: func(keys []K) (index[K], error) {
					var idx, err = newNativeTree(keys, width)
					return idx, err
				},
			})
		}
	}

	variants = append(variants, levelTreeImplementations[K]()...)
	for _, layout := range []struct {
		name   string
		width  int
		height int
	}{
		{"mapped-w16", 16, 1},
		{"blocked-w16", 16, 2},
		{"recursive-w16", 16, 0},
		{"veb", 1, 0},
	} {
		variants = append(variants, implementation[K]{name: layout.name, build: func(keys []K) (index[K], error) {
			var tree, err = newPackedTree(keys, layout.width, layout.height)
			return tree, err
		}})
	}

	return variants
}

func levelTreeImplementations[K key]() (variants []implementation[K]) {
	var schedules = []struct {
		name   string
		widths []int
	}{
		{name: "levels-w8", widths: []int{8}},
		{name: "levels-w16", widths: []int{16}},
		{name: "levels-w32", widths: []int{32}},
		{name: "levels-w8-16-32", widths: []int{8, 16, 32}},
		{name: "levels-w32-16-8", widths: []int{32, 16, 8}},
		{name: "levels-w8-16", widths: []int{8, 16}},
		{name: "levels-w32-16", widths: []int{32, 16}},
	}

	for _, schedule := range schedules {
		variants = append(variants, implementation[K]{
			name: schedule.name,
			build: func(keys []K) (index[K], error) {
				var idx, err = newLevelTree(keys, schedule.widths)
				return idx, err
			},
		})
	}

	return variants
}

func makeLevelDirectory(length int, widths []int) (levels []treeLevel, err error) {
	if len(widths) == 0 {
		return nil, fmt.Errorf("level tree requires a width schedule")
	}
	for _, width := range widths {
		if width < 1 || width > 128 {
			return nil, fmt.Errorf("level tree width %d is outside [1, 128]", width)
		}
	}

	var entries [bits.UintSize]treeLevel
	levels = entries[:0]
	var nodes = 1
	for base := 0; base < length; {
		var width = widths[min(len(levels), len(widths)-1)]
		var remaining = length - base
		// The final level can stop partway through its available child slots.
		var count = min(nodes, (remaining-1)/width+1)
		levels = append(levels, treeLevel{base: base, width: width, nodes: count})
		base += min(remaining, count*width)
		nodes = count * (width + 1)
	}

	var directory = make([]treeLevel, len(levels))
	copy(directory, levels)
	return directory, nil
}

func checkLevelTrees[K key](t *testing.T) {
	var maxKey = ^K(0)
	var signBoundary = maxKey/2 + 1
	var queries = []K{0, 1, 2, 3, signBoundary - 1, signBoundary, signBoundary + 1, maxKey - 1, maxKey}
	var rng = seededRand(7107)
	for range 64 {
		queries = append(queries, K(rng.Uint64()))
	}

	var datasets = [][]K{nil, {0}, {maxKey}, {0, 1, signBoundary, maxKey}}
	for _, n := range []int{7, 19, 63, 73, 81, 82, 153, 511, 1000} {
		var keys, err = makeKeys[K](n, uniform, uint64(n))
		if err != nil {
			t.Fatal(err)
		}
		datasets = append(datasets, keys)
	}

	for _, widths := range [][]int{{1}, {8}, {8, 16, 32}, {32, 16, 8}, {8, 16}, {32, 16}, {2, 128, 1}, {128, 1}} {
		for _, keys := range datasets {
			var tree, err = newLevelTree(keys, widths)
			if err != nil {
				t.Fatal(err)
			}
			for _, query := range queries {
				checkLevelTreeKey(t, tree, keys, query)
			}

			for _, query := range keys {
				checkLevelTreeKey(t, tree, keys, query)
				if query < maxKey {
					checkLevelTreeKey(t, tree, keys, query+1)
				}
			}
		}
	}
}

func checkLevelTreeKey[K key](t *testing.T, tree *levelTree[K], keys []K, query K) {
	t.Helper()
	var rank, _ = slices.BinarySearch(keys, query)
	var want K
	if rank < len(keys) {
		want = keys[rank]
	}
	if got, ok := tree.lowerBound(query); got != want || ok != (rank < len(keys)) {
		t.Fatalf("levels %v, %d keys, query %d: got (%d, %t), want (%d, %t)",
			tree.levels, len(keys), query, got, ok, want, rank < len(keys))
	}
}

func checkLevelTreeAllocations[K key](t *testing.T) {
	var keys, err = makeKeys[K](4096, sparse, 7107)
	if err != nil {
		t.Fatal(err)
	}
	var tree *levelTree[K]
	if tree, err = newLevelTree(keys, []int{8, 16, 32}); err != nil {
		t.Fatal(err)
	}
	var query = keys[len(keys)/2] - 1
	var allocs = testing.AllocsPerRun(1000, func() {
		tree.lowerBound(query)
	})
	if allocs != 0 {
		t.Fatalf("lookup allocated %v times per call", allocs)
	}
}

func eytzingerImplementations[K key]() (variants []implementation[K]) {
	variants = append(variants, eytzingerImplementation[K]("eytzinger-go", false, 0))
	if nativeEytzinger {
		var item K
		var width = unsafe.Sizeof(item)
		variants = append(variants,
			eytzingerImplementation[K]("eytzinger-arm64", true, 0),
			eytzingerImplementation[K]("eytzinger-prefetch64", true, uint(bits.TrailingZeros(uint(64/width)))),
			eytzingerImplementation[K]("eytzinger-prefetch128", true, uint(bits.TrailingZeros(uint(128/width)))),
		)
	}

	return variants
}

func eytzingerImplementation[K key](name string, native bool, shift uint) (impl implementation[K]) {
	impl.name = name
	impl.build = func(keys []K) (index[K], error) {
		return newEytzinger(keys, native, shift), nil
	}
	return impl
}

func binarySearches[K key]() (variants []implementation[K]) {
	return []implementation[K]{
		{
			name: "stdlib",
			build: func(keys []K) (index[K], error) {
				return newSorted(keys), nil
			},
		},
		{
			name: "branchless",
			build: func(keys []K) (index[K], error) {
				return newBranchless(keys), nil
			},
		},
	}
}

func resultKey[K key](value K, ok bool) (encoded K) {
	if ok {
		return value ^ K(0x9e3779b9)
	}

	return ^K(0)
}

func reportFootprint(b *testing.B, f footprint, length int) {
	b.ReportMetric(float64(f.bytes), "retained-bytes")
	b.ReportMetric(float64(f.bytes)/float64(length), "retained-B/key")
	if f.strideBytes > 0 {
		b.ReportMetric(float64(f.strideBytes), "stride-B")
	}
	if f.directoryBytes > 0 {
		b.ReportMetric(float64(f.directoryBytes), "directory-B")
	}
	if f.depth > 0 {
		b.ReportMetric(float64(f.depth), "levels")
	}
	if f.storedLanes > 0 {
		b.ReportMetric(float64(f.usedLanes)/float64(f.storedLanes), "lane-occupancy")
	}
}

func reportLookups(b *testing.B, count uint64) {
	b.ReportMetric(float64(count)/b.Elapsed().Seconds(), "lookups/s")
}

func reportQuerySetup[K key](b *testing.B, w workload[K], dataset, queries time.Duration) {
	var item K
	b.ReportMetric(float64(dataset.Nanoseconds()), "dataset-ns")
	b.ReportMetric(float64(queries.Nanoseconds()), "query-setup-ns")
	b.ReportMetric(float64(len(w.queries))*float64(unsafe.Sizeof(item)), "query-bytes")
}

func percentile(samples []int64, percent int) (value int64) {
	var rank = (len(samples)*percent + 99) / 100
	return samples[rank-1]
}

func timerMedian() (median int64) {
	var samples [2048]int64
	for i := range samples {
		var start = time.Now()
		samples[i] = time.Since(start).Nanoseconds()
	}

	slices.Sort(samples[:])
	return percentile(samples[:], 50)
}

func batchLookup[K key](idx index[K]) (lookup func(queries, values []K, found []bool)) {
	if optimized, ok := idx.(batchIndex[K]); ok {
		return optimized.lookupBatch
	}

	return func(queries, values []K, found []bool) {
		for i, query := range queries {
			values[i], found[i] = idx.lowerBound(query)
		}
	}
}

func validateBatches[K key](
	w workload[K], values []K, found []bool, lookup func(queries, values []K, found []bool),
) (err error) {
	var size = len(values)
	for start := 0; start < len(w.queries); start += size {
		lookup(w.queries[start:start+size], values, found)
		for i, value := range values {
			var want = w.expected[start+i]
			if found[i] != want.ok || (found[i] && value != want.value) {
				return fmt.Errorf("batch result %d: got (%d, %t), want (%d, %t)",
					start+i, value, found[i], want.value, want.ok)
			}
		}
	}

	return nil
}

func parseChoices[T ~string](raw, label string, valid []T) (choices []T, err error) {
	for _, part := range strings.Split(raw, ",") {
		var choice = T(strings.TrimSpace(part))
		if !slices.Contains(valid, choice) {
			return nil, fmt.Errorf("invalid %s value %q", label, choice)
		}
		choices = append(choices, choice)
	}

	return choices, nil
}

func isPowerOfTwo(n int) (ok bool) {
	return n > 0 && n&(n-1) == 0
}

func checkPackedTree[K key](t *testing.T) {
	for _, size := range []int{0, 1, 2, 7, 16, 17, 33, 288, 289, 305, 1025, 6401, 87013} {
		var keys, err = makeKeys[K](size, uniform, 17)
		if err != nil {
			t.Fatal(err)
		}
		if size > 0 && size%2 == 1 {
			keys[size-1] = ^K(0)
		}
		for _, width := range []int{1, 3, 16} {
			var source *levelTree[K]
			if source, err = newLevelTree(keys, []int{width}); err != nil {
				t.Fatal(err)
			}
			for _, height := range []int{0, 1, 2} {
				var tree *packedTree[K]
				if tree, err = newPackedTree(keys, width, height); err != nil {
					t.Fatal(err)
				}
				var occupied = make([]bool, size)
				for node, offset := range tree.offsets {
					for i := range min(width, size-node*width) {
						var pos = int(offset) + i
						if occupied[pos] || tree.keys[pos] != source.keys[node*width+i] {
							t.Fatalf("width %d height %d node %d invalid physical lane %d", width, height, node, pos)
						}
						occupied[pos] = true
					}
				}

				for _, query := range append(slices.Clone(keys), 0, ^K(0), ^K(0)/2, 1) {
					var value, ok = tree.lowerBound(query)
					var rank, _ = slices.BinarySearch(keys, query)
					if ok != (rank < size) || (ok && value != keys[rank]) {
						t.Fatalf("width %d height %d size %d query %d got (%d,%t), want rank %d", width, height, size, query, value, ok, rank)
					}
				}

				if allocs := testing.AllocsPerRun(100, func() { tree.lowerBound(1) }); allocs != 0 {
					t.Fatal(allocs)
				}
			}
		}
	}
}

func batchImplementations[K key]() (variants []implementation[K]) {
	for _, name := range []string{"interleaved-scalar", "interleaved-neon", "interleaved-hybrid"} {
		if name != "interleaved-scalar" && !neon.Available {
			continue
		}
		variants = append(variants, implementation[K]{name: name, build: func(keys []K) (index[K], error) {
			return newInterleaved(keys, name != "interleaved-scalar", name == "interleaved-hybrid")
		}})
	}
	return variants
}

func checkInterleaved[K key](t *testing.T) {
	for _, impl := range batchImplementations[K]() {
		t.Run(impl.name, func(t *testing.T) {
			for _, n := range []int{0, 1, 15, 16, 17, 288, 289, 4097} {
				var keys, err = makeKeys[K](n, uniform, 319)
				if err != nil {
					t.Fatal(err)
				}
				if n%2 != 0 {
					keys[n-1] = ^K(0)
				}
				var idx index[K]
				if idx, err = impl.build(keys); err != nil {
					t.Fatal(err)
				}
				var lookup = batchLookup(idx)
				var queries [69]K
				var rng = seededRand(901)
				for i := range queries {
					queries[i] = K(rng.Uint64())
					if i%2 == 0 && n > 0 {
						queries[i] = keys[i%n]
					}
				}

				queries[1], queries[2], queries[3] = 0, ^K(0), ^K(0)
				var check = func() {
					var values [69]K
					var found [69]bool
					for length := 0; length <= len(queries); length++ {
						lookup(queries[:length], values[:length], found[:length])
						for i, q := range queries[:length] {
							var rank, _ = slices.BinarySearch(keys, q)
							if found[i] != (rank < n) || (found[i] && values[i] != keys[rank]) {
								t.Errorf("n=%d length=%d query=%d got %d, %t", n, length, q, values[i], found[i])
								return
							}
						}
					}
				}
				var wg sync.WaitGroup
				for range 3 {
					wg.Add(1)
					go func() {
						defer wg.Done()
						check()
					}()
				}

				wg.Wait()
				var values [69]K
				var found [69]bool
				if allocs := testing.AllocsPerRun(100, func() { lookup(queries[:], values[:], found[:]) }); allocs != 0 {
					t.Fatalf("got %g allocs/batch", allocs)
				}
			}
		})
	}
}

func checkCompetitors[K uint32 | uint64](t *testing.T) {
	var keys, err = makeKeys[K](4097, sparse, 42)
	if err != nil {
		t.Fatal(err)
	}

	var cases = []struct {
		name    string
		build   func([]K) (competitor[K], error)
		ordered bool
		scans   bool
	}{
		{"map", makeMapCompetitor[K], false, false},
		{"mutable", makeMutableCompetitor[K], true, true},
		{"google", makeBTreeCompetitor[K], true, true},
		{"bplus", makeBPlusCompetitor[K], true, true},
		{"scalar", func(keys []K) (competitor[K], error) {
			return makeTreeCompetitor(keys, 16, true)
		}, true, !neon.Available},
		{"native", func(keys []K) (competitor[K], error) {
			return makeTreeCompetitor(keys, 32, false)
		}, true, neon.Available},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			for _, dataset := range [][]K{nil, {0, 1, ^K(0)}, keys} {
				var idx, buildErr = tt.build(dataset)
				if buildErr != nil {
					t.Fatal(buildErr)
				}
				if (idx.bound != nil) != tt.ordered || (idx.read != nil) != tt.scans {
					t.Fatal("unexpected support for ordered operations")
				}

				var queries = []K{0, 1, 2, ^K(0) / 2, ^K(0) - 1, ^K(0)}
				for _, rank := range []int{30, 31, 32, 63, 64, 1024, 4096} {
					if rank < len(dataset) {
						queries = append(queries, dataset[rank]-1, dataset[rank])
					}
				}

				var wg sync.WaitGroup
				for range 4 {
					wg.Add(1)
					go func() {
						defer wg.Done()
						checkCompetitorQueries(t, idx, dataset, queries)
					}()
				}

				wg.Wait()
			}
		})
	}
}

func checkCompetitorQueries[K key](t *testing.T, idx competitor[K], keys, queries []K) {
	t.Helper()
	var membership = competitor[K]{contains: idx.contains}
	for _, query := range queries {
		var rank, exact = slices.BinarySearch(keys, query)
		if got, ok := membership.lowerBound(query); ok != exact || (ok && got != query) {
			t.Errorf("membership(%d) = (%d, %t), want exact=%t", query, got, ok, exact)
		}
		if idx.bound == nil {
			continue
		}
		if got, ok := idx.lowerBound(query); ok != (rank < len(keys)) || (ok && got != keys[rank]) {
			t.Errorf("lowerBound(%d) = (%d, %t), want rank %d", query, got, ok, rank)
		}
		if idx.read == nil {
			continue
		}

		var buf [1024]K
		for _, length := range []int{0, 16, len(buf)} {
			var want = keys[rank:min(rank+length, len(keys))]
			var n = idx.scan(query, buf[:length])
			if n != len(want) || !slices.Equal(buf[:n], want) {
				t.Errorf("incorrect scan at %d with %d slots", query, length)
			}
		}
	}
}
