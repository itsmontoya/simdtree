package bench

import (
	"slices"
	"testing"
	"unsafe"

	"github.com/itsmontoya/simdtree/internal/neon"
)

const leafWidth = 16

func newLeafTree[K key](keys []K) (t *leafTree[K]) {
	t = &leafTree[K]{keys: make([]K, len(keys))}
	copy(t.keys, keys)
	if len(keys) == 0 {
		return t
	}

	// Each leaf boundary appears once. Promote every seventeenth boundary
	// to its parent and store the other sixteen together.
	var boundaries = (len(keys) - 1) / leafWidth
	var storage = make([]K, boundaries)
	for span := leafWidth; boundaries > 0; span *= leafWidth + 1 {
		var parents = boundaries / (leafWidth + 1)
		var level = storage[parents:boundaries:boundaries]
		for i := range level {
			var boundary = i + i/leafWidth + 1
			level[i] = keys[boundary*span-1]
		}

		t.levels = append(t.levels, level)
		boundaries = parents
	}

	slices.Reverse(t.levels)
	return t
}

type leafTree[K key] struct {
	keys   []K
	levels [][]K
}

func (t *leafTree[K]) rank(query K) (rank int) {
	var node int
	for _, level := range t.levels {
		var first = node * leafWidth
		var keys = level[first:min(first+leafWidth, len(level))]
		node = node*(leafWidth+1) + neon.Slot(keys, query)
	}

	var first = node * leafWidth
	return first + neon.Slot(t.keys[first:min(first+leafWidth, len(t.keys))], query)
}

func (t *leafTree[K]) lowerBound(query K) (value K, ok bool) {
	var rank = t.rank(query)
	if rank == len(t.keys) {
		return value, false
	}

	return t.keys[rank], true
}

func (t *leafTree[K]) scan(start K, dst []K) (count int) {
	return copy(dst, t.keys[t.rank(start):])
}

func (t *leafTree[K]) footprint() (f footprint) {
	var item K
	var size = uint64(unsafe.Sizeof(item))
	f.directoryBytes = uint64(cap(t.levels)) * uint64(unsafe.Sizeof(t.keys))
	f.depth = len(t.levels)
	if len(t.keys) > 0 {
		f.depth++
		f.directoryBytes += uint64((len(t.keys)-1)/leafWidth) * size
	}
	f.bytes = uint64(unsafe.Sizeof(*t)) + uint64(len(t.keys))*size + f.directoryBytes
	f.usedLanes = uint64(len(t.keys))
	f.storedLanes = f.usedLanes
	return f
}

func Test_leafTree_scan(t *testing.T) {
	t.Run("uint32", checkLeafTree[uint32])
	t.Run("uint64", checkLeafTree[uint64])
}

func checkLeafTree[K key](t *testing.T) {
	for _, n := range []int{0, 1, 15, 16, 17, 271, 272, 273, 4625, 10000} {
		var keys = make([]K, n)
		for i := range keys {
			keys[i] = K(2*i + 1)
		}

		var tree = newLeafTree(keys)
		var buf [33]K
		for query := range 2*n + 2 {
			var rank, _ = slices.BinarySearch(keys, K(query))
			var value, ok = tree.lowerBound(K(query))
			if ok != (rank < n) || (ok && value != keys[rank]) {
				t.Fatalf("length %d, query %d: got (%d,%t), want rank %d", n, query, value, ok, rank)
			}
			var count = tree.scan(K(query), buf[:])
			if !slices.Equal(buf[:count], keys[rank:min(rank+len(buf), n)]) {
				t.Fatalf("length %d, query %d: incorrect scan", n, query)
			}
		}
	}
}
