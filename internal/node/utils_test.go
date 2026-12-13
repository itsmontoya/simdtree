package node

import (
	"fmt"
	"math/rand/v2"
	"slices"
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
				benchmarkScalarSlot(b, keys, queries, ScalarSlot[K])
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

func Test_Slot(t *testing.T) {
	t.Run("uint32", checkSlots[uint32])
	t.Run("uint64", checkSlots[uint64])
}

func checkSlots[K Key](t *testing.T) {
	var keys [MaxWidth]K
	var maximum = ^K(0)
	for i := range keys {
		keys[i] = maximum/2 - MaxWidth + K(2*i)
	}

	keys[MaxWidth-1] = maximum
	for width := 0; width <= len(keys); width++ {
		var live = keys[:width]
		for _, query := range []K{0, keys[0], keys[0] + 1, maximum / 2, maximum - 1, maximum} {
			var want, _ = slices.BinarySearch(live, query)
			if got := Slot(live, query); got != want {
				t.Fatalf("Slot width %d query %d = %d, want %d", width, query, got, want)
			}
			if got := ScalarSlot(live, query); got != want {
				t.Fatalf("ScalarSlot width %d query %d = %d, want %d", width, query, got, want)
			}
		}
	}
}
