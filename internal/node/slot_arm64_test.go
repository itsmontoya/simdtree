//go:build !purego

package node

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"unsafe"
)

var benchmarkSlotSum int

func Test_SlotARM64(t *testing.T) {
	testSlot[uint32](t)
	testSlot[uint64](t)
}

func testSlot[K Key](t *testing.T) {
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
			if got := Slot(live, query); got != want {
				t.Fatalf("width %d, query %d got %d, want %d", width, query, got, want)
			}
		}
	}
}

func BenchmarkSlotReduction(b *testing.B) {
	b.Run("key=uint32", benchmarkSlotReductions[uint32])
	b.Run("key=uint64", benchmarkSlotReductions[uint64])
}

func benchmarkSlotReductions[K Key](b *testing.B) {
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

			benchmarkSlotReduction(b, keys, queries[:])
		})
	}
}

func benchmarkSlotReduction[K Key](b *testing.B, keys, queries []K) {
	var pos, sum int
	var mask = len(queries) - 1
	b.ReportAllocs()
	for b.Loop() {
		sum += Slot(keys, queries[pos&mask])
		pos++
	}

	benchmarkSlotSum = sum
}
