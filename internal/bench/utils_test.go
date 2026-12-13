package bench

import (
	"fmt"
	"math/bits"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/itsmontoya/simdtree/internal/neon"
)

func searchImplementations[K key]() (variants []implementation[K]) {
	variants = append(binarySearches[K](), eytzingerImplementations[K]()...)
	for _, width := range []int{2, 4, 7, 8, 15, 16, 31, 32, 63, 64, 128} {
		variants = append(variants, implementation[K]{
			name: fmt.Sprintf("scalar-w%d", width),
			build: func(keys []K) (index[K], error) {
				var idx, err = newScalarTree(keys, width)
				return idx, err
			},
		})
		if neon.Available {
			variants = append(variants, implementation[K]{
				name: fmt.Sprintf("neon-w%d", width),
				build: func(keys []K) (index[K], error) {
					var idx, err = newNEONTree(keys, width)
					return idx, err
				},
			})
		}
	}

	return variants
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
