package bench

import (
	"fmt"
	"math"
	"unsafe"

	"github.com/itsmontoya/simdtree/internal/neon"
)

func newLevelTree[K key](sorted []K, widths []int) (t *levelTree[K], err error) {
	var item K
	if len(sorted) > math.MaxInt/int(unsafe.Sizeof(item)) {
		return nil, fmt.Errorf("level tree key array exceeds integer limit")
	}
	for i := 1; i < len(sorted); i++ {
		if sorted[i-1] >= sorted[i] {
			return nil, fmt.Errorf("level tree keys must be strictly increasing")
		}
	}

	t = &levelTree[K]{}
	if t.levels, err = makeLevelDirectory(len(sorted), widths); err != nil {
		return nil, err
	}
	if len(t.levels) != 0 {
		t.keys = make([]K, len(sorted))
		t.fill(sorted, 0, 0, 0)
	}

	return t, nil
}

// levelTree packs each level into an interval in a single key array.
type levelTree[K key] struct {
	keys   []K
	levels []treeLevel
}

func (t *levelTree[K]) lowerBound(query K) (value K, ok bool) {
	var node int
	for _, level := range t.levels {
		var keys = t.nodeKeys(level, node)
		if len(keys) == 0 {
			break
		}

		var slot = neon.Slot(keys, query)
		if slot < len(keys) {
			value, ok = keys[slot], true
			if value == query {
				return value, true
			}
		}

		node = node*(level.width+1) + slot
	}

	return value, ok
}

func (t *levelTree[K]) nodeKeys(level treeLevel, node int) (keys []K) {
	if node >= level.nodes {
		return nil
	}

	var start = level.base + node*level.width
	return t.keys[start:min(start+level.width, len(t.keys))]
}

func (t *levelTree[K]) fill(sorted []K, depth, node, rank int) (next int) {
	var level = t.levels[depth]
	var keys = t.nodeKeys(level, node)
	if len(keys) == 0 || depth+1 == len(t.levels) {
		return rank + copy(keys, sorted[rank:])
	}

	var child = node * (level.width + 1)
	for slot := range keys {
		rank = t.fill(sorted, depth+1, child+slot, rank)
		keys[slot] = sorted[rank]
		rank++
	}

	return t.fill(sorted, depth+1, child+len(keys), rank)
}

func (t *levelTree[K]) footprint() (f footprint) {
	var item K
	f.directoryBytes = uint64(cap(t.levels)) * uint64(unsafe.Sizeof(treeLevel{}))
	f.bytes = uint64(unsafe.Sizeof(*t)) + f.directoryBytes + uint64(cap(t.keys))*uint64(unsafe.Sizeof(item))
	f.depth = len(t.levels)
	f.usedLanes = uint64(len(t.keys))
	f.storedLanes = f.usedLanes
	return f
}
