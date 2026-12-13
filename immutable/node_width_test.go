package immutable

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"unsafe"
)

var benchmarkLayoutChecksum uint64

func BenchmarkNodeAlignment(b *testing.B) {
	b.Run("key=uint32", benchmarkNodeAlignment[uint32])
	b.Run("key=uint64", benchmarkNodeAlignment[uint64])
}

func benchmarkNodeAlignment[K Key](b *testing.B) {
	var item K
	var keyBytes = int(unsafe.Sizeof(item))
	for _, size := range []int{1000, 4194304, 10000000} {
		b.Run(fmt.Sprintf("keys=%d", size), func(b *testing.B) {
			var workload = makeLayoutWorkload[K](size)
			for _, stride := range [...]int{64, 128} {
				b.Run(fmt.Sprintf("stride=%d", stride), func(b *testing.B) {
					for _, align := range [...]int{0, 64, 128} {
						b.Run(fmt.Sprintf("align=%d", align), func(b *testing.B) {
							var tree, err = NewTree(workload.keys, stride/keyBytes)
							if err != nil {
								b.Fatal(err)
							}

							var slack int
							if align != 0 {
								tree.keys, slack = alignSlab(tree.keys, align)
							}

							var residue = uintptr(unsafe.Pointer(&tree.keys[0])) % 128
							if align != 0 && residue != uintptr(align%128) {
								b.Fatalf("slab alignment %d produced residue %d", align, residue)
							}

							workload.benchmarkChained(b, tree.LowerBound)
							var stats = tree.Stats()
							b.ReportMetric(float64(residue), "base-mod128")
							b.ReportMetric(float64(stride), "stride-B")
							b.ReportMetric(float64(slack), "alignment-slack-B")
							b.ReportMetric(float64(stats.RetainedBytes+uint64(slack)), "retained-bytes")
							b.ReportMetric(float64(stats.Depth), "levels")
							b.ReportMetric(float64(stats.UsedLanes)/float64(stats.StoredLanes), "lane-occupancy")
						})
					}
				})
			}
		})
	}
}

func BenchmarkChildAddress(b *testing.B) {
	b.Run("key=uint32", benchmarkChildAddress[uint32])
	b.Run("key=uint64", benchmarkChildAddress[uint64])
}

func benchmarkChildAddress[K Key](b *testing.B) {
	for _, size := range []int{1000, 4194304, 10000000} {
		b.Run(fmt.Sprintf("keys=%d", size), func(b *testing.B) {
			var workload = makeLayoutWorkload[K](size)
			for _, width := range [...]int{8, 16} {
				b.Run(fmt.Sprintf("width=%d", width), func(b *testing.B) {
					var tree, err = NewTree(workload.keys, width)
					if err != nil {
						b.Fatal(err)
					}

					b.Run("address=arithmetic", func(b *testing.B) {
						workload.benchmarkChained(b, tree.LowerBoundScalar)
						b.ReportMetric(float64(tree.Stats().RetainedBytes), "retained-bytes")
					})
					b.Run("address=stored", func(b *testing.B) {
						var stored = newStoredChildTree(tree)
						workload.benchmarkChained(b, stored.lowerBound)
						b.ReportMetric(float64(stored.retainedBytes()), "retained-bytes")
					})
				})
			}
		})
	}
}

func Test_alignSlab(t *testing.T) {
	testAlignSlab(t, []uint32{0, 1 << 31, ^uint32(0)})
	testAlignSlab(t, []uint64{0, 1 << 63, ^uint64(0)})
}

func testAlignSlab[K Key](t *testing.T, keys []K) {
	t.Helper()
	for _, align := range []int{64, 128} {
		var aligned, slack = alignSlab(keys, align)
		var residue = uintptr(unsafe.Pointer(&aligned[0])) % 128
		var item K
		if residue != uintptr(align%128) || slack != 128-int(unsafe.Sizeof(item)) || !slices.Equal(keys, aligned) {
			t.Fatalf("aligned slab %d has residue %d, slack %d and keys %v", align, residue, slack, aligned)
		}
	}
}

// alignSlab selects either residue zero or residue 64 modulo 128. This gives
// the 64-byte experiment a different base alignment from the 128-byte case.
func alignSlab[K Key](keys []K, alignment int) (aligned []K, slackBytes int) {
	var item K
	var keyBytes = int(unsafe.Sizeof(item))
	var slack = 128/keyBytes - 1
	var backing = make([]K, len(keys)+slack)
	var base = uintptr(unsafe.Pointer(&backing[0]))
	var start = int((uintptr(alignment)-base)&127) / keyBytes
	aligned = backing[start : start+len(keys) : start+len(keys)]
	copy(aligned, keys)
	return aligned, slack * keyBytes
}

func makeLayoutWorkload[K Key](length int) (w layoutWorkload[K]) {
	const traceSize = 131072
	w.keys = make([]K, length)
	var stride = uint64(^K(0)) / uint64(length)
	for i := range w.keys {
		w.keys[i] = K(uint64(i) * stride)
	}

	var rng = rand.New(rand.NewPCG(61212, 93))
	var queries, answers = make([]K, traceSize), make([]K, traceSize)
	for i := range queries {
		var rank = rng.IntN(length - 1)
		if i%2 == 0 {
			queries[i] = w.keys[rank]
			answers[i] = w.keys[rank]
			continue
		}

		queries[i] = w.keys[rank] + K(rng.Uint64N(stride-1)+1)
		answers[i] = w.keys[rank+1]
	}

	rng.Shuffle(traceSize, func(i, j int) {
		queries[i], queries[j] = queries[j], queries[i]
		answers[i], answers[j] = answers[j], answers[i]
	})

	w.queries, w.answers = queries, answers
	return w
}

type layoutWorkload[K Key] struct {
	keys    []K
	queries []K
	answers []K
}

func (w *layoutWorkload[K]) benchmarkChained(b *testing.B, lookup func(K) (K, bool)) {
	var mask = len(w.queries) - 1
	var encoded = make([]K, len(w.queries))
	for i, query := range w.queries {
		var value, ok = lookup(query)
		if !ok || value != w.answers[i] {
			b.Fatalf("query %d got (%d, %t), want (%d, true)", query, value, ok, w.answers[i])
		}
		encoded[i] = query ^ w.answers[(i-1)&mask]
	}

	var pos int
	var prior = w.answers[mask]
	var ok bool
	b.ReportAllocs()
	for b.Loop() {
		prior, ok = lookup(encoded[pos&mask] ^ prior)
		pos++
	}

	if !ok || prior != w.answers[(pos-1)&mask] {
		b.Fatal("lookup chain ended with the wrong result")
	}
	benchmarkLayoutChecksum = uint64(prior)
}
