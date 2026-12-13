package kv

import (
	"math/rand/v2"
	"runtime"
	"slices"
	"testing"
)

const (
	benchmarkEntryCount = 262144
	benchmarkQueryCount = 32768
)

var benchmarkChecksum uint64

type benchmarkKey interface {
	uint32 | uint64
}

type benchmarkValue interface {
	[1]uint64 | [2]uint64 | [4]uint64 | [8]uint64 | [16]uint64 | [32]uint64
}

type benchmarkLookup[K benchmarkKey, V benchmarkValue] func(K) (V, bool)
type benchmarkBuilder[K benchmarkKey, V benchmarkValue] func([]K, []V) (benchmarkLookup[K, V], error)

// BenchmarkKV compares build cost, retained heap, and exact value lookups.
func BenchmarkKV(b *testing.B) {
	b.Run("key=uint32", benchmarkValueSizes[uint32])
	b.Run("key=uint64", benchmarkValueSizes[uint64])
}

func benchmarkValueSizes[K benchmarkKey](b *testing.B) {
	b.Run("bytes=8", benchmarkKV[K, [1]uint64])
	b.Run("bytes=16", benchmarkKV[K, [2]uint64])
	b.Run("bytes=32", benchmarkKV[K, [4]uint64])
	b.Run("bytes=64", benchmarkKV[K, [8]uint64])
	b.Run("bytes=128", benchmarkKV[K, [16]uint64])
	b.Run("bytes=256", benchmarkKV[K, [32]uint64])
}

func benchmarkKV[K benchmarkKey, V benchmarkValue](b *testing.B) {
	var f = makeBenchmarkFixture[K, V]()
	var implementations = []struct {
		name  string
		build benchmarkBuilder[K, V]
	}{
		{"split", makeSplitLookup[K, V]},
		{"inline", makeInlineLookup[K, V]},
		{"indirect", makeIndirectLookup[K, V]},
		{"map", makeMapLookup[K, V]},
		{"bplus", makeBPlusLookup[K, V]},
		{"sorted", makeSortedLookup[K, V]},
	}
	for _, impl := range implementations {
		b.Run("impl="+impl.name, func(b *testing.B) {
			b.Run("op=build", func(b *testing.B) {
				f.measureBuild(b, impl.build)
			})
			b.Run("op=hit", func(b *testing.B) {
				f.measureLookup(b, impl.build, false)
			})
			b.Run("op=mixed", func(b *testing.B) {
				f.measureLookup(b, impl.build, true)
			})
		})
	}
}

func makeBenchmarkFixture[K benchmarkKey, V benchmarkValue]() (f benchmarkFixture[K, V]) {
	f.keys = make([]K, benchmarkEntryCount)
	f.values = make([]V, benchmarkEntryCount)
	for i := range f.keys {
		f.keys[i] = K(4*i + 2)
		for word := range len(f.values[i]) {
			f.values[i][word] = uint64(f.keys[i])*33 + uint64(word)
		}
	}

	return f
}

type benchmarkFixture[K benchmarkKey, V benchmarkValue] struct {
	keys   []K
	values []V
}

func (f *benchmarkFixture[K, V]) queries(mixed bool) (queries []K) {
	var random = rand.New(rand.NewPCG(1, 2))
	queries = make([]K, benchmarkQueryCount)
	for i, rank := range random.Perm(len(f.keys))[:len(queries)] {
		queries[i] = f.keys[rank]
		if mixed && i < len(queries)/2 {
			queries[i]++
		}
	}

	random.Shuffle(len(queries), func(i, j int) {
		queries[i], queries[j] = queries[j], queries[i]
	})
	return queries
}

func (f *benchmarkFixture[K, V]) validate(b *testing.B, lookup benchmarkLookup[K, V], queries []K) {
	b.Helper()
	for _, query := range queries {
		var want V
		var index, found = slices.BinarySearch(f.keys, query)
		if found {
			want = f.values[index]
		}
		if value, ok := lookup(query); value != want || ok != found {
			b.Fatalf("Get(%d) = (%v, %v), want (%v, %v)", query, value, ok, want, found)
		}
	}
}

func (f *benchmarkFixture[K, V]) measureLookup(b *testing.B, build benchmarkBuilder[K, V], mixed bool) {
	var lookup, err = build(f.keys, f.values)
	if err != nil {
		b.Fatal(err)
	}
	var queries = f.queries(mixed)
	f.validate(b, lookup, queries)

	var (
		index    int
		checksum uint64
	)

	b.ReportAllocs()
	for b.Loop() {
		var value, _ = lookup(queries[index])
		checksum += value[0] + value[len(value)-1]
		index = (index + 1) & (benchmarkQueryCount - 1)
	}

	benchmarkChecksum = checksum
}

func (f *benchmarkFixture[K, V]) measureBuild(b *testing.B, build benchmarkBuilder[K, V]) {
	var (
		before, after runtime.MemStats
		lookup        benchmarkLookup[K, V]
		err           error
	)

	b.ReportAllocs()
	runtime.GC()
	runtime.ReadMemStats(&before)
	for b.Loop() {
		if lookup, err = build(f.keys, f.values); err != nil {
			b.Fatal(err)
		}
	}

	runtime.GC()
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(f)
	runtime.KeepAlive(lookup)
	var retained = float64(after.HeapAlloc) - float64(before.HeapAlloc)
	b.ReportMetric(retained, "retained-bytes")
	b.ReportMetric(retained/float64(len(f.keys)), "retained-B/key")
}
