package simdtree

import (
	"errors"
	"math"
	"math/bits"
	"unsafe"
)

const maxNodeWidth = 128

const (
	scalarSlotBinary = iota
	scalarSlotBorrow
	scalarSlotLinear
)

var (
	// ErrInvalidWidth indicates that a node width is outside [1, 128].
	ErrInvalidWidth = errors.New("simdtree: node width must be in [1, 128]")
	// ErrUnsortedKeys indicates repeated or descending input keys.
	ErrUnsortedKeys = errors.New("simdtree: keys must be strictly increasing")
	// ErrTreeTooLarge indicates that the padded key array exceeds the integer size limit.
	ErrTreeTooLarge = errors.New("simdtree: key array size exceeds integer limit")
)

func treeNodes[K Key](length, width int) (nodes int, err error) {
	switch {
	case width < 1 || width > maxNodeWidth:
		return 0, ErrInvalidWidth
	case length == 0:
		return 0, nil
	}

	var item K
	nodes = (length-1)/width + 1
	// Keys take at least four bytes. Bounding the allocation by MaxInt also
	// bounds a node's child index, which can be at most twice the stored lanes.
	if nodes > math.MaxInt/int(unsafe.Sizeof(item))/width {
		return 0, ErrTreeTooLarge
	}

	return nodes, nil
}

func strictlyIncreasing[K Key](keys []K) (ok bool) {
	for i := 1; i < len(keys); i++ {
		if keys[i-1] >= keys[i] {
			return false
		}
	}

	return true
}

func lowerBoundSlot[K Key](keys []K, query K) (slot int) {
	switch scalarSlot {
	case scalarSlotBorrow:
		return lowerBoundSlotByBorrow(keys, query)
	case scalarSlotLinear:
		return lowerBoundSlotLinear(keys, query)
	}

	var end = len(keys)
	for slot < end {
		var probe = slot + (end-slot)/2
		switch {
		case keys[probe] < query:
			slot = probe + 1
		default:
			end = probe
		}
	}

	return slot
}

func lowerBoundSlotByBorrow[K Key](keys []K, query K) (slot int) {
	if len(keys) == 0 {
		return 0
	}

	for remaining := len(keys); remaining > 1; {
		var half = remaining / 2
		// The borrow is one when the separator is below the query.
		var _, below = bits.Sub64(uint64(keys[slot+half]), uint64(query), 0)
		slot += half & -int(below)
		remaining -= half
	}

	var _, below = bits.Sub64(uint64(keys[slot]), uint64(query), 0)
	return slot + int(below)
}

func lowerBoundSlotLinear[K Key](keys []K, query K) (slot int) {
	for i, key := range keys {
		if key >= query {
			return i
		}
	}

	return len(keys)
}
