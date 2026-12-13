package bench

import (
	"testing"
	"unsafe"

	"github.com/itsmontoya/simdtree/internal/neon"
)

const batchWindow = 32

func newInterleaved[K key](keys []K, vector, across bool) (t *interleaved[K], err error) {
	t = &interleaved[K]{vector: vector, across: across}
	if t.levelTree, err = newLevelTree(keys, []int{16}); err != nil {
		return nil, err
	}

	return t, nil
}

// interleaved advances every active query one level before visiting the next.
type interleaved[K key] struct {
	*levelTree[K]
	vector bool
	across bool
}

func (t *interleaved[K]) footprint() (f footprint) {
	f = t.levelTree.footprint()
	f.bytes += uint64(unsafe.Sizeof(*t))
	return f
}

func (t *interleaved[K]) lookupBatch(queries, values []K, found []bool) {
	for start := 0; start < len(queries); start += batchWindow {
		var end = min(len(queries), start+batchWindow)
		t.window(queries[start:end], values[start:end], found[start:end])
	}
}

func (t *interleaved[K]) window(queries, values []K, found []bool) {
	var nodes [batchWindow]int
	var slots [batchWindow]K
	clear(values)
	clear(found)
	for depth, level := range t.levels {
		var lanes int
		if depth == 0 && t.across {
			lanes = rootSlots(t.nodeKeys(level, 0), queries, slots[:])
		}
		for i, query := range queries {
			var keys = t.nodeKeys(level, nodes[i])
			if len(keys) == 0 {
				continue
			}
			var slot int
			switch {
			case i < lanes:
				slot = int(slots[i])
			case t.vector:
				slot = neon.Slot(keys, query)
			default:
				for slot < len(keys) && keys[slot] < query {
					slot++
				}
			}
			if slot < len(keys) {
				values[i], found[i] = keys[slot], true
				if values[i] == query {
					nodes[i] = len(t.keys)
					continue
				}
			}
			nodes[i] = nodes[i]*(level.width+1) + slot
		}
	}
}

func Test_interleaved_lookupBatch(t *testing.T) {
	t.Run("uint32", checkInterleaved[uint32])
	t.Run("uint64", checkInterleaved[uint64])
}
