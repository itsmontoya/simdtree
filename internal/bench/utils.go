package bench

import (
	"fmt"
	"math/bits"
	"math/rand/v2"
	"slices"
	"sort"
	"unsafe"
)

const eytzingerAlignment = 128

func makeAlignedKeys[K key](length int) (keys []K, reserved int) {
	var item K
	var width = int(unsafe.Sizeof(item))
	var storage = make([]K, length+eytzingerAlignment/width-1)
	var address = uintptr(unsafe.Pointer(&storage[0]))
	var offset = int(-address&(eytzingerAlignment-1)) / width
	return storage[offset : offset+length : offset+length], cap(storage)
}

func fillEytzinger[K key](storage, sorted []K, node uint, rank int) (next int) {
	if node >= uint(len(storage)) {
		return rank
	}

	rank = fillEytzinger(storage, sorted, node*2, rank)
	storage[node] = sorted[rank]
	return fillEytzinger(storage, sorted, node*2+1, rank+1)
}

func searchEytzingerGo[K key](keys []K, query K) (node uint) {
	node = 1
	for node < uint(len(keys)) {
		var _, right = bits.Sub64(uint64(keys[node]), uint64(query), 0)
		node = node*2 + uint(right)
	}

	return ancestorAfterLeft(node)
}

// The last left edge identifies the lowest ancestor that can bound the query.
func ancestorAfterLeft(node uint) (parent uint) {
	return node >> (bits.TrailingZeros(^node) + 1)
}

func seededRand(seed uint64) (rng *rand.Rand) {
	return rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
}

func makeKeys[K key](size int, dist distribution, seed uint64) (keys []K, err error) {
	var maxKey = uint64(^K(0))
	if size < 0 || uint64(size) > maxKey {
		return nil, fmt.Errorf("invalid %s data set size %d for key domain", dist, size)
	}

	keys = make([]K, size)
	if size == 0 {
		return keys, nil
	}

	var rng = seededRand(seed)
	switch dist {
	case sequential:
		for i := range keys {
			keys[i] = K(i)
		}
	case uniform:
		fillUniform(keys, rng)
	case clustered:
		fillClusters(keys, maxKey, rng)
	case sparse:
		var stride = maxKey / uint64(size)
		for i := range keys {
			keys[i] = K(uint64(i)*stride + stride/2)
		}
	case skewed:
		var dense = size - size/10
		var boundary = max(maxKey/32, uint64(dense))
		fillStrata(keys[:dense], 0, boundary, rng)
		fillStrata(keys[dense:], boundary, maxKey, rng)
	default:
		return nil, fmt.Errorf("unknown data distribution %q", dist)
	}

	return keys, nil
}

func fillUniform[K key](keys []K, rng *rand.Rand) {
	var unique int
	for unique < len(keys) {
		for i := unique; i < len(keys); i++ {
			keys[i] = K(rng.Uint64())
		}

		slices.Sort(keys)
		unique = len(slices.Compact(keys))
	}
}

func fillClusters[K key](keys []K, maxKey uint64, rng *rand.Rand) {
	var (
		clusters  = min(16, len(keys))
		perBucket = len(keys) / clusters
		extraKeys = len(keys) % clusters
		spacing   = maxKey / uint64(clusters)
		extra     = maxKey % uint64(clusters)
	)

	for i := range clusters {
		var first = i*perBucket + min(i, extraKeys)
		var end = (i+1)*perBucket + min(i+1, extraKeys)
		var floor = uint64(i)*spacing + min(uint64(i), extra)
		var width = max(spacing/16, uint64(end-first))
		fillStrata(keys[first:end], floor, floor+width, rng)
	}
}

// Each partition contributes one key, so clustered and skewed data need no
// uniqueness map. The input range is half-open and wide enough for the slice.
func fillStrata[K key](keys []K, floor, ceiling uint64, rng *rand.Rand) {
	if len(keys) == 0 {
		return
	}

	var stride = (ceiling - floor) / uint64(len(keys))
	for i := range keys {
		keys[i] = K(floor + uint64(i)*stride + rng.Uint64N(stride))
	}
}

func fillHits[K key](queries, keys []K, access pattern, rng *rand.Rand) {
	switch access {
	case ascending:
		for i := range queries {
			queries[i] = keys[i%len(keys)]
		}
	case zipfian:
		var zipf = rand.NewZipf(rng, 1.2, 1, uint64(len(keys)-1))
		for i := range queries {
			queries[i] = keys[zipf.Uint64()]
		}
	case hot:
		var ranks = make([]int, min(16, len(keys)))
		for i := range ranks {
			ranks[i] = rng.IntN(len(keys))
		}

		for i := range queries {
			var rank = ranks[rng.IntN(len(ranks))]
			if rng.IntN(10) == 0 {
				rank = rng.IntN(len(keys))
			}
			queries[i] = keys[rank]
		}
	default:
		for i := range queries {
			queries[i] = keys[rng.IntN(len(keys))]
		}
	}
}

func fillMisses[K key](queries, keys []K, access pattern, rng *rand.Rand) (kind string, err error) {
	if len(keys) == 0 {
		for i := range queries {
			queries[i] = K(rng.Uint64())
		}

		return "outside", nil
	}

	var (
		first    = uint64(keys[0])
		last     = uint64(keys[len(keys)-1])
		interior = last - first - uint64(len(keys)-1)
		exterior = first + (uint64(^K(0)) - last)
		useGaps  = access != outside && interior > 0
	)

	switch {
	case useGaps:
		kind = "gap"
	case exterior > 0:
		kind = "outside"
	default:
		return "", fmt.Errorf("no %s miss keys available", access)
	}

	for i := range queries {
		switch {
		case access == mixed && i%2 == 0:
			queries[i] = keys[rng.IntN(len(keys))]
		case useGaps:
			queries[i] = sampleGap(keys, rng.Uint64N(interior))
		default:
			queries[i] = sampleOutside[K](first, last, rng.Uint64N(exterior))
		}
	}

	if access == mixed {
		rng.Shuffle(len(queries), func(i, j int) {
			queries[i], queries[j] = queries[j], queries[i]
		})
	}

	return kind, nil
}

func sampleGap[K key](keys []K, rank uint64) (value K) {
	var first = uint64(keys[0])
	// Locate the first key with more than rank missing values before it.
	// Exactly pos data keys precede the missing value at rank.
	var pos = sort.Search(len(keys), func(i int) bool {
		return uint64(keys[i])-first-uint64(i) > rank
	})
	return K(first + uint64(pos) + rank)
}

func sampleOutside[K key](first, last, rank uint64) (value K) {
	if rank < first {
		return K(rank)
	}

	return K(last + 1 + (rank - first))
}
