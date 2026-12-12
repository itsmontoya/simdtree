package simdtree

import (
	"unsafe"

	"github.com/itsmontoya/simdtree/internal/avx"
	"github.com/itsmontoya/simdtree/internal/neon"
)

// NewTree builds a tree from strictly increasing keys in unsigned order.
// Width is the number of separators per node and must be in [1, 128].
// The tree owns its keys, so the caller can reuse sorted after construction.
func NewTree[K Key](sorted []K, width int) (t *Tree[K], err error) {
	var nodes int
	if nodes, err = treeNodes[K](len(sorted), width); err != nil {
		return nil, err
	}
	if !strictlyIncreasing(sorted) {
		return nil, ErrUnsortedKeys
	}

	t = &Tree[K]{keys: make([]K, nodes*width), length: len(sorted), width: width, nodes: nodes}
	if nodes != 0 {
		t.fill(sorted, 0, 0)
		for i := t.length; i < len(t.keys); i++ {
			t.keys[i] = ^K(0)
		}
	}

	return t, nil
}

// Tree is an immutable breadth-first search index safe for concurrent reads.
// The zero value is an empty index.
type Tree[K Key] struct {
	keys   []K
	length int
	width  int
	nodes  int
}

// Len returns the number of indexed keys.
func (t *Tree[K]) Len() (length int) {
	return t.length
}

// Contains reports whether the tree contains query.
func (t *Tree[K]) Contains(query K) (ok bool) {
	var value, found = t.LowerBound(query)
	return found && value == query
}

// LowerBound returns the least indexed key at or above query.
// It returns zero and false if no such key exists.
func (t *Tree[K]) LowerBound(query K) (value K, ok bool) {
	if neon.Available {
		return neon.LowerBound(t.keys, t.length, t.width, t.nodes, query)
	}

	if avx.Available() {
		var index = avx.Search(t.keys[:t.length], t.width, query)
		switch {
		case index == t.length:
			return value, false
		case index >= 0:
			return t.keys[index], true
		}
	}

	return t.LowerBoundScalar(query)
}

// LowerBoundScalar uses the portable Go traversal for the same query and layout.
func (t *Tree[K]) LowerBoundScalar(query K) (value K, ok bool) {
	for node := 0; node < t.nodes; {
		var keys = t.liveKeys(node)
		var slot = lowerBoundSlot(keys, query)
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

// Stats returns the layout and its structural byte count.
// The byte count includes the tree header and allocated key lanes.
func (t *Tree[K]) Stats() (s Stats) {
	var item K
	s.Nodes = t.nodes
	s.NodeWidth = t.width
	s.UsedLanes = t.length
	s.StoredLanes = len(t.keys)
	s.RetainedBytes = uint64(unsafe.Sizeof(*t)) + uint64(cap(t.keys))*uint64(unsafe.Sizeof(item))
	if t.nodes == 0 {
		return s
	}

	s.Depth = 1
	for node := t.nodes - 1; node > 0; node = (node - 1) / (t.width + 1) {
		s.Depth++
	}

	return s
}

func (t *Tree[K]) liveKeys(node int) (keys []K) {
	var start = node * t.width
	return t.keys[start:min(start+t.width, t.length)]
}

// fill writes one node and its descendants in key order.
func (t *Tree[K]) fill(sorted []K, node, rank int) (next int) {
	var keys = t.liveKeys(node)
	var child = node*(t.width+1) + 1
	if child >= t.nodes {
		return rank + copy(keys, sorted[rank:])
	}

	for slot := range keys {
		if child+slot < t.nodes {
			rank = t.fill(sorted, child+slot, rank)
		}
		keys[slot] = sorted[rank]
		rank++
	}

	if child+len(keys) < t.nodes {
		return t.fill(sorted, child+len(keys), rank)
	}

	return rank
}
