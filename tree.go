// Package simdtree provides an immutable ordered key-value index for unsigned keys.
package simdtree

import (
	"errors"
	"iter"

	"github.com/itsmontoya/simdtree/internal/node"
)

var (
	// ErrMismatchedLengths indicates unequal key and value counts.
	ErrMismatchedLengths = errors.New("simdtree: keys and values must have the same length")
	// ErrUnsortedKeys indicates duplicate or descending keys.
	ErrUnsortedKeys = errors.New("simdtree: keys must be strictly increasing")
)

// NewTree builds a tree from strictly increasing keys and their corresponding values.
// It returns ErrMismatchedLengths for unequal lengths and ErrUnsortedKeys
// for duplicate or descending keys. Empty slices are valid.
// The tree copies both slices. Values containing references still share
// their underlying data with the caller.
func NewTree[K Key, V any](keys []K, values []V) (t *Tree[K, V], err error) {
	if len(keys) != len(values) {
		return nil, ErrMismatchedLengths
	}

	for i := 1; i < len(keys); i++ {
		if keys[i-1] >= keys[i] {
			return nil, ErrUnsortedKeys
		}
	}

	t = &Tree[K, V]{
		keys:   make([]K, len(keys)),
		values: make([]V, len(values)),
		nodes:  nodeCount(len(keys)),
	}
	walkLayout(len(keys), func(index, rank, count int) {
		copy(t.keys[index:index+count], keys[rank:rank+count])
		copy(t.values[index:index+count], values[rank:rank+count])
	})
	return t, nil
}

// Tree stores keys and values in corresponding positions in separate breadth-first
// slices. Its zero value is empty. Concurrent reads are safe. Callers must
// synchronize changes to any mutable data referenced by stored values.
type Tree[K Key, V any] struct {
	keys   []K
	values []V
	nodes  int
}

// Len returns the number of entries.
func (t *Tree[K, V]) Len() (length int) {
	return len(t.keys)
}

// Get returns the value for query, or the zero value and false if query is absent.
func (t *Tree[K, V]) Get(query K) (value V, ok bool) {
	var index = t.lowerBoundIndex(query)
	if index < 0 || t.keys[index] != query {
		return value, false
	}

	return t.values[index], true
}

// LowerBound returns the first entry whose key is at least query.
// It returns zero values and false if no such entry exists.
func (t *Tree[K, V]) LowerBound(query K) (key K, value V, ok bool) {
	var index = t.lowerBoundIndex(query)
	if index < 0 {
		return key, value, false
	}

	return t.keys[index], t.values[index], true
}

// From yields entries in ascending key order starting at the first key at least start.
// Breaking out of the loop stops traversal immediately.
func (t *Tree[K, V]) From(start K) (entries iter.Seq2[K, V]) {
	return func(yield func(K, V) bool) {
		if t.nodes > 0 {
			t.visit(0, start, yield)
		}
	}
}

func (t *Tree[K, V]) lowerBoundIndex(query K) (index int) {
	index = -1
	for n := 0; n < t.nodes; {
		var base = n * nodeWidth
		var keys = t.keys[base:min(base+nodeWidth, len(t.keys))]
		var slot = node.Slot(keys, query)
		if slot < len(keys) {
			index = base + slot
			if keys[slot] == query {
				return index
			}
		}

		n = firstChild(n) + slot
	}

	return index
}

func (t *Tree[K, V]) visit(n int, start K, yield func(K, V) bool) (more bool) {
	var base = n * nodeWidth
	var keys = t.keys[base:min(base+nodeWidth, len(t.keys))]
	var slot int
	if start != 0 {
		slot = node.Slot(keys, start)
	}

	// Only the first visited child can have keys below start.
	var child = firstChild(n) + slot
	if child < t.nodes && !t.visit(child, start, yield) {
		return false
	}

	for i, key := range keys[slot:] {
		if !yield(key, t.values[base+slot+i]) {
			return false
		}
		child++
		if child < t.nodes && !t.visit(child, 0, yield) {
			return false
		}
	}

	return true
}
