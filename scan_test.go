package simdtree

import (
	"iter"
	"slices"
	"testing"

	"github.com/dmitrydikun/bptree"
)

// BenchmarkKVScan measures the seek and consumption of 16 consecutive entries.
func BenchmarkKVScan(b *testing.B) {
	b.Run("key=uint32", benchmarkScanSizes[uint32])
	b.Run("key=uint64", benchmarkScanSizes[uint64])
}

func benchmarkScanSizes[K benchmarkKey](b *testing.B) {
	b.Run("bytes=8", benchmarkScan[K, [1]uint64])
	b.Run("bytes=64", benchmarkScan[K, [8]uint64])
	b.Run("bytes=256", benchmarkScan[K, [32]uint64])
}

func benchmarkScan[K benchmarkKey, V benchmarkValue](b *testing.B) {
	var f = makeBenchmarkFixture[K, V]()
	b.Run("impl=split", func(b *testing.B) {
		var tree, err = NewTree(f.keys, f.values)
		if err != nil {
			b.Fatal(err)
		}

		measureScan(b, &f, tree.From)
	})
	b.Run("impl=sorted", func(b *testing.B) {
		var keys, values = slices.Clone(f.keys), slices.Clone(f.values)
		measureScan(b, &f, func(start K) iter.Seq2[K, V] {
			return func(yield func(K, V) bool) {
				var i, _ = slices.BinarySearch(keys, start)
				for ; i < len(keys); i++ {
					if !yield(keys[i], values[i]) {
						return
					}
				}
			}
		})
	})
	b.Run("impl=bplus", func(b *testing.B) {
		var tree = bptree.NewBPTree[K](64)
		for i, key := range f.keys {
			tree.Insert(key, f.values[i])
		}

		measureScan(b, &f, func(start K) iter.Seq2[K, V] {
			return func(yield func(K, V) bool) {
				var it = tree.Iterator(&start, nil)
				for {
					var pair, ok = it.Next()
					if !ok || !yield(pair.Key, pair.Value.(V)) {
						return
					}
				}
			}
		})
	})
}

func measureScan[K benchmarkKey, V benchmarkValue](b *testing.B, f *benchmarkFixture[K, V], from func(K) iter.Seq2[K, V]) {
	const length = 16
	var queries = f.queries(true)
	for i, start := range queries {
		var rank, _ = slices.BinarySearch(f.keys, start)
		if rank > len(f.keys)-length {
			rank = len(f.keys) - length
			queries[i] = f.keys[rank]
		}

		var count int
		for key, value := range from(queries[i]) {
			if key != f.keys[rank+count] || value != f.values[rank+count] {
				b.Fatalf("scan from %d disagrees at offset %d", queries[i], count)
			}
			count++
			if count == length {
				break
			}
		}

		if count != length {
			b.Fatalf("short scan from %d", queries[i])
		}
	}

	var checksum uint64
	var pos, count int
	var consume = func(key K, value V) bool {
		checksum += uint64(key) + value[0] + value[len(value)-1]
		count++
		return count < length
	}

	b.ReportAllocs()
	for b.Loop() {
		count = 0
		from(queries[pos])(consume)
		pos = (pos + 1) & (benchmarkQueryCount - 1)
	}

	benchmarkChecksum = checksum
}
