//go:build !purego

package neon

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"unsafe"
)

var benchmarkSlotSum int

func Test_splitSlot(t *testing.T) {
	testSplitSlot[uint32](t)
	testSplitSlot[uint64](t)
}

func testSplitSlot[K key](t *testing.T) {
	t.Helper()
	var keys [128]K
	var maxKey = ^K(0)
	var step = maxKey / K(len(keys))
	for i := range keys {
		keys[i] = K(i)*step + 1
	}

	keys[len(keys)-1] = maxKey
	for width := 0; width <= len(keys); width++ {
		var live = keys[:width]
		for _, query := range []K{0, 1, 2, maxKey/2 + 1, maxKey - 1, maxKey} {
			var want, _ = slices.BinarySearch(live, query)
			if got := splitSlot(live, query); got != want {
				t.Fatalf("width %d, query %d got %d, want %d", width, query, got, want)
			}
		}
	}
}

func BenchmarkSlotReduction(b *testing.B) {
	b.Run("key=uint32", benchmarkSlotReductions[uint32])
	b.Run("key=uint64", benchmarkSlotReductions[uint64])
}

func benchmarkSlotReductions[K key](b *testing.B) {
	var item K
	var keyBytes = int(unsafe.Sizeof(item))
	for _, stride := range []int{16, 32, 64, 128, 256, 512} {
		b.Run(fmt.Sprintf("stride=%d", stride), func(b *testing.B) {
			var keys = make([]K, stride/keyBytes)
			var maxKey = ^K(0)
			var step = maxKey / K(len(keys))
			for i := range keys {
				keys[i] = K(i) * step
			}

			var rng = rand.New(rand.NewPCG(34, 981))
			var queries [4096]K
			for i := range queries {
				queries[i] = K(rng.Uint64())
			}

			b.Run("impl=one", func(b *testing.B) {
				benchmarkSlotReduction(b, keys, queries[:], Slot[K])
			})
			b.Run("impl=split", func(b *testing.B) {
				benchmarkSlotReduction(b, keys, queries[:], splitSlot[K])
			})
		})
	}
}

func benchmarkSlotReduction[K key](b *testing.B, keys, queries []K, slot func([]K, K) int) {
	var pos, sum int
	var mask = len(queries) - 1
	b.ReportAllocs()
	for b.Loop() {
		sum += slot(keys, queries[pos&mask])
		pos++
	}

	benchmarkSlotSum = sum
}

func splitSlot[K key](keys []K, query K) (slot int) {
	var data = unsafe.Pointer(unsafe.SliceData(keys))
	if unsafe.Sizeof(query) == 4 {
		return slotSplit32(data, len(keys), uint32(query))
	}

	return slotSplit64(data, len(keys), uint64(query))
}
