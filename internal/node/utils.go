package node

import (
	"errors"
	"math/bits"

	"github.com/itsmontoya/simdtree/internal/neon"
)

// MaxWidth is the maximum number of separators in a node.
const MaxWidth = 128

// ErrInvalidWidth indicates that a node width is outside [1, 128].
var ErrInvalidWidth = errors.New("simdtree: node width must be in [1, 128]")

const (
	scalarSlotBinary = iota
	scalarSlotBorrow
	scalarSlotLinear
)

// Slot returns the number of keys below query in a sorted node.
func Slot[K Key](keys []K, query K) (slot int) {
	if neon.Available {
		return neon.Slot(keys, query)
	}

	return ScalarSlot(keys, query)
}

// ScalarSlot selects a slot using the configured portable search strategy.
func ScalarSlot[K Key](keys []K, query K) (slot int) {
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
