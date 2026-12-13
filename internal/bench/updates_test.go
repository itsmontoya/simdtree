package bench

import (
	"math/rand/v2"
	"testing"

	"github.com/dmitrydikun/bptree"
	"github.com/google/btree"
	"github.com/itsmontoya/simdtree/mutable"
)

func BenchmarkUpdates(b *testing.B) {
	b.Run("key=uint32", benchmarkUpdates[uint32])
	b.Run("key=uint64", benchmarkUpdates[uint64])
}

func benchmarkUpdates[K uint32 | uint64](b *testing.B) {
	const size = 1_000_000
	var rng = rand.New(rand.NewPCG(123, 456))
	var keys = make([]K, 65536)
	for i, rank := range rng.Perm(size)[:len(keys)] {
		keys[i] = K(rank*2 + 1)
	}

	for _, op := range []string{"insert", "delete"} {
		b.Run("op="+op, func(b *testing.B) {
			b.Run("impl=mutable-w32", func(b *testing.B) {
				var tree, err = mutable.NewTree[K](32)
				if err != nil {
					b.Fatal(err)
				}

				measureUpdates(b, size, keys, op, func(k K) { tree.Insert(k) }, func(k K) { tree.Delete(k) }, tree.Contains)
			})
			b.Run("impl=map", func(b *testing.B) {
				var m = make(map[K]struct{}, size+len(keys))
				measureUpdates(b, size, keys, op, func(k K) { m[k] = struct{}{} }, func(k K) { delete(m, k) }, func(k K) bool {
					var _, ok = m[k]
					return ok
				})
			})
			b.Run("impl=google", func(b *testing.B) {
				var tree = btree.NewOrderedG[K](32)
				measureUpdates(b, size, keys, op, func(k K) { tree.ReplaceOrInsert(k) }, func(k K) { tree.Delete(k) }, tree.Has)
			})
			b.Run("impl=bplus", func(b *testing.B) {
				var tree = bptree.NewBPTree[K](64)
				measureUpdates(b, size, keys, op, func(k K) { tree.Insert(k, struct{}{}) }, func(k K) { tree.Delete(k) }, func(k K) bool {
					var _, ok = tree.Find(k)
					return ok
				})
			})
		})
	}
}

func measureUpdates[K key](b *testing.B, size int, keys []K, op string, insert, remove func(K), contains func(K) bool) {
	for i := range size {
		insert(K(i * 2))
	}

	var adding = op == "insert"
	var update, undo = insert, remove
	if !adding {
		update, undo = remove, insert
		for _, k := range keys {
			insert(k)
		}
	}

	b.ReportAllocs()
	for b.Loop() {
		for _, k := range keys {
			update(k)
		}

		b.StopTimer()
		for _, k := range keys {
			if contains(k) != adding {
				b.Fatalf("%s failed for %v", op, k)
			}
			undo(k)
		}

		b.StartTimer()
	}

	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/(float64(b.N)*float64(len(keys))), "ns/key")
}
