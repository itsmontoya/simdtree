package bench

import (
	"math/bits"
	"unsafe"
)

func newEytzinger[K key](keys []K, native bool, prefetch uint) (e *eytzinger[K]) {
	var storage, reserved = makeAlignedKeys[K](len(keys) + 1)
	fillEytzinger(storage, keys, 1, 0)
	return &eytzinger[K]{
		keys:     storage,
		reserved: reserved,
		native:   native,
		prefetch: prefetch,
	}
}

type eytzinger[K key] struct {
	keys     []K
	reserved int
	native   bool
	prefetch uint
}

func (e *eytzinger[K]) lowerBound(query K) (value K, ok bool) {
	var node = e.lowerBoundNode(query)
	if node == 0 {
		return value, false
	}

	return e.keys[node], true
}

func (e *eytzinger[K]) lowerBoundNode(query K) (node uint) {
	if e.native {
		return searchEytzingerNative(e.keys, query, e.prefetch)
	}

	return searchEytzingerGo(e.keys, query)
}

func (e *eytzinger[K]) scan(start K, dst []K) (count int) {
	var node = e.lowerBoundNode(start)
	for node != 0 && count < len(dst) {
		dst[count] = e.keys[node]
		count++
		node = e.successor(node)
	}

	return count
}

func (e *eytzinger[K]) successor(node uint) (next uint) {
	var right = node*2 + 1
	if right >= uint(len(e.keys)) {
		return ancestorAfterLeft(node)
	}

	for right*2 < uint(len(e.keys)) {
		right *= 2
	}

	return right
}

func (e *eytzinger[K]) footprint() (f footprint) {
	var item K
	f.bytes = uint64(unsafe.Sizeof(*e)) + uint64(e.reserved)*uint64(unsafe.Sizeof(item))
	f.depth = bits.Len(uint(len(e.keys) - 1))
	f.usedLanes = uint64(len(e.keys) - 1)
	f.storedLanes = uint64(len(e.keys))
	return f
}
