package simdtree

import (
	"fmt"
	"math/rand/v2"
	"testing"
)

var benchmarkSlotChecksum uint64

func BenchmarkScalarSlot(b *testing.B) {
	b.Run("key=uint32", benchmarkScalarSlots[uint32])
	b.Run("key=uint64", benchmarkScalarSlots[uint64])
}

func benchmarkScalarSlots[K Key](b *testing.B) {
	for _, width := range []int{2, 4, 8, 16, 32, 64, 128} {
		b.Run(fmt.Sprintf("width=%d", width), func(b *testing.B) {
			var keys = make([]K, width)
			for i := range keys {
				keys[i] = K(2*i + 2)
			}

			var rng = rand.New(rand.NewPCG(101, 431))
			var queries = make([]K, 32768)
			for i := range queries {
				queries[i] = K(rng.IntN(width*2 + 2))
			}

			b.Run("impl=binary", func(b *testing.B) {
				benchmarkScalarSlot(b, keys, queries, lowerBoundSlot[K])
			})
			b.Run("impl=linear", func(b *testing.B) {
				benchmarkScalarSlot(b, keys, queries, lowerBoundSlotLinear[K])
			})
		})
	}
}

func benchmarkScalarSlot[K Key](b *testing.B, keys, queries []K, selectSlot func([]K, K) int) {
	var (
		checksum uint64
		pos      int
		mask     = len(queries) - 1
	)

	for b.Loop() {
		checksum += uint64(selectSlot(keys, queries[pos&mask]))
		pos++
	}

	benchmarkSlotChecksum = checksum
}
