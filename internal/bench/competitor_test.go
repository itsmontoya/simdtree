package bench

import (
	"testing"

	"github.com/dmitrydikun/bptree"
	"github.com/google/btree"
	"github.com/itsmontoya/simdtree/immutable"
	"github.com/itsmontoya/simdtree/internal/neon"
	"github.com/itsmontoya/simdtree/mutable"
)

func makeMutableCompetitor[K key](keys []K) (c competitor[K], err error) {
	var tree *mutable.Tree[K]
	if tree, err = mutable.NewTree[K](32); err != nil {
		return c, err
	}
	for _, k := range keys {
		tree.Insert(k)
	}

	return competitor[K]{contains: tree.Contains, bound: tree.LowerBound, read: tree.Scan}, nil
}

func makeMapCompetitor[K key](keys []K) (c competitor[K], err error) {
	var entries = make(map[K]struct{}, len(keys))
	for _, k := range keys {
		entries[k] = struct{}{}
	}

	c.contains = func(q K) bool {
		var _, ok = entries[q]
		return ok
	}
	return c, nil
}

func makeBTreeCompetitor[K key](keys []K) (c competitor[K], err error) {
	var tree = btree.NewOrderedG[K](32)
	for _, k := range keys {
		tree.ReplaceOrInsert(k)
	}

	c.contains = tree.Has
	c.bound = func(q K) (value K, ok bool) {
		tree.AscendGreaterOrEqual(q, func(k K) bool {
			value, ok = k, true
			return false
		})
		return value, ok
	}
	c.read = func(start K, dst []K) (n int) {
		if len(dst) == 0 {
			return 0
		}

		tree.AscendGreaterOrEqual(start, func(k K) bool {
			dst[n] = k
			n++
			return n < len(dst)
		})
		return n
	}
	return c, nil
}

func makeBPlusCompetitor[K uint32 | uint64](keys []K) (c competitor[K], err error) {
	var tree = bptree.NewBPTree[K](64)
	for _, k := range keys {
		tree.Insert(k, struct{}{})
	}

	c.contains = func(q K) bool {
		var _, ok = tree.Find(q)
		return ok
	}
	c.bound = func(q K) (K, bool) {
		var pair, ok = tree.Iterator(&q, nil).Next()
		return pair.Key, ok
	}
	c.read = func(start K, dst []K) int {
		var it = tree.Iterator(&start, nil)
		for i := range dst {
			var pair, ok = it.Next()
			if !ok {
				return i
			}
			dst[i] = pair.Key
		}

		return len(dst)
	}
	return c, nil
}

func makeTreeCompetitor[K key](keys []K, width int, scalar bool) (c competitor[K], err error) {
	var tree *immutable.Tree[K]
	if tree, err = immutable.NewTree(keys, width); err != nil {
		return c, err
	}

	switch scalar {
	case true:
		c.contains = func(q K) bool {
			var value, ok = tree.LowerBoundScalar(q)
			return ok && value == q
		}
		c.bound = tree.LowerBoundScalar
	default:
		c.contains = tree.Contains
		c.bound = tree.LowerBound
	}

	// Scan uses neon.Slot, with a scalar fallback even on AVX hosts.
	// Register the shared traversal once under the path it actually runs.
	if scalar != neon.Available {
		c.read = tree.Scan
	}
	return c, nil
}

type competitor[K key] struct {
	contains func(K) bool
	bound    func(K) (K, bool)
	read     func(K, []K) int
}

// Membership queries feed the same dependency chain as lower bounds, using
// the queried key on a hit and the common absent-key encoding on a miss.
func (c *competitor[K]) lowerBound(q K) (value K, ok bool) {
	if c.bound == nil {
		return q, c.contains(q)
	}

	return c.bound(q)
}

func (c *competitor[K]) scan(start K, dst []K) (count int) {
	return c.read(start, dst)
}

// External libraries do not expose object sizes. Build benchmarks measure
// retained heap separately for all implementations.
func (c *competitor[K]) footprint() (f footprint) {
	return footprint{}
}

func Test_competitor(t *testing.T) {
	t.Run("uint32", checkCompetitors[uint32])
	t.Run("uint64", checkCompetitors[uint64])
}
