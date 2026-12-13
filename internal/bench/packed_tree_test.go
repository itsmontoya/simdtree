package bench

import (
	"fmt"
	"math"
	"testing"
	"unsafe"

	"github.com/itsmontoya/simdtree/internal/neon"
)

func newPackedTree[K key](keys []K, width, blockHeight int) (t *packedTree[K], err error) {
	if uint64(len(keys)) > math.MaxUint32 || blockHeight < 0 || blockHeight > 2 {
		return nil, fmt.Errorf("packed tree requires 32-bit offsets and block height 0, 1 or 2")
	}

	var source *levelTree[K]
	if source, err = newLevelTree(keys, []int{width}); err != nil {
		return nil, err
	}
	var nodes int
	for _, level := range source.levels {
		nodes += level.nodes
	}

	t = &packedTree[K]{keys: make([]K, len(keys)), offsets: make([]uint32, nodes), width: width, depth: len(source.levels)}
	switch blockHeight {
	case 1:
		copy(t.keys, source.keys)
		for node := range t.offsets {
			t.offsets[node] = uint32(node * width)
		}
	default:
		t.pack(source.keys, 0, t.depth, blockHeight, 0)
	}
	return t, nil
}

// packedTree stores the physical start of each logical breadth-first node.
type packedTree[K key] struct {
	keys    []K
	offsets []uint32
	width   int
	depth   int
}

// A zero block height recursively halves the remaining height. Fixed blocks
// emit at most two levels before packing each frontier subtree in turn.
func (t *packedTree[K]) pack(source []K, node, height, blockHeight, cursor int) (next int) {
	if node >= len(t.offsets) {
		return cursor
	}
	if height == 1 {
		t.offsets[node] = uint32(cursor)
		var start = node * t.width
		return cursor + copy(t.keys[cursor:], source[start:min(start+t.width, len(source))])
	}

	var top = min(blockHeight, height-1)
	if blockHeight == 0 {
		top = (height + 1) / 2
	}
	cursor = t.pack(source, node, top, blockHeight, cursor)
	var first, end = node, node + 1
	for range top {
		first = first*(t.width+1) + 1
		end = min(end*(t.width+1)+1, len(t.offsets))
		if first >= end {
			return cursor
		}
	}

	for child := first; child < end; child++ {
		cursor = t.pack(source, child, height-top, blockHeight, cursor)
	}

	return cursor
}

func (t *packedTree[K]) lowerBound(query K) (value K, ok bool) {
	if t.width == 1 {
		return t.binaryBound(query)
	}

	for node := 0; node < len(t.offsets); {
		var start = int(t.offsets[node])
		// A partial logical node can precede other blocks in physical order.
		var live = min(t.width, len(t.keys)-node*t.width)
		var keys = t.keys[start : start+live]
		var slot = neon.Slot(keys, query)
		if slot < len(keys) {
			value, ok = keys[slot], true
			if value == query {
				return value, true
			}
		}
		node = node*(t.width+1) + 1 + slot
	}

	return value, ok
}

func (t *packedTree[K]) binaryBound(query K) (value K, ok bool) {
	for node := 0; node < len(t.offsets); {
		var key = t.keys[t.offsets[node]]
		node = 2*node + 1
		if key < query {
			node++
			continue
		}
		value, ok = key, true
		if key == query {
			return value, true
		}
	}

	return value, ok
}

func (t *packedTree[K]) footprint() (f footprint) {
	var item K
	f.directoryBytes = uint64(cap(t.offsets)) * 4
	f.bytes = uint64(unsafe.Sizeof(*t)) + uint64(cap(t.keys))*uint64(unsafe.Sizeof(item)) + f.directoryBytes
	f.depth = t.depth
	f.strideBytes = t.width * int(unsafe.Sizeof(item))
	f.usedLanes = uint64(len(t.keys))
	f.storedLanes = f.usedLanes
	return f
}

func Test_packedTree_lowerBound(t *testing.T) {
	t.Run("uint32", checkPackedTree[uint32])
	t.Run("uint64", checkPackedTree[uint64])
}
