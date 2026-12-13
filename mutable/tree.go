// Package mutable provides an ordered set with incremental insertion and deletion.
package mutable

import (
	"iter"

	"github.com/itsmontoya/simdtree/internal/node"
)

// Key is an unsigned key supported by Tree.
type Key = node.Key

// ErrInvalidWidth indicates a width outside [1, 128].
var ErrInvalidWidth = node.ErrInvalidWidth

// NewTree creates an empty tree with up to width keys per leaf.
// Width must be in [1, 128]. Branches hold up to max(3, width) children.
func NewTree[K Key](width int) (t *Tree[K], err error) {
	if width < 1 || width > node.MaxWidth {
		return nil, ErrInvalidWidth
	}

	return &Tree[K]{width: width}, nil
}

// Tree is a B+ tree of unique keys. Its zero value uses width 32.
// Do not copy a tree after first use. Concurrent readers are safe, but
// callers must exclude all other access during writes, including iteration.
type Tree[K Key] struct {
	root   *page[K]
	width  int
	length int
}

// Len returns the number of distinct keys.
func (t *Tree[K]) Len() (length int) {
	return t.length
}

// Insert adds key and reports whether it was absent.
func (t *Tree[K]) Insert(key K) (added bool) {
	if t.root == nil {
		if t.width == 0 {
			t.width = 32
		}
		t.root = newPage[K](t.width, false)
	}

	var right *page[K]
	if right, added = t.root.insert(key); !added {
		return false
	}

	if right != nil {
		var root = newPage[K](max(3, t.width), true)
		root.children = append(root.children, t.root, right)
		root.keys = append(root.keys, t.root.high(), right.high())
		t.root = root
	}

	t.length++
	return true
}

// Delete removes key and reports whether it was present.
func (t *Tree[K]) Delete(key K) (removed bool) {
	if t.root == nil || !t.root.remove(key) {
		return false
	}

	t.length--
	switch {
	case t.length == 0:
		t.root = nil
	case len(t.root.children) == 1:
		t.root = t.root.children[0]
	}

	return true
}

// Contains reports whether key is present.
func (t *Tree[K]) Contains(key K) (ok bool) {
	var value, found = t.LowerBound(key)
	return found && value == key
}

// LowerBound returns the least key at or above query, or zero and false.
func (t *Tree[K]) LowerBound(query K) (value K, ok bool) {
	var leaf, slot = t.seek(query)
	if leaf == nil {
		return value, false
	}

	return leaf.keys[slot], true
}

func (t *Tree[K]) seek(query K) (leaf *page[K], slot int) {
	for p := t.root; p != nil; {
		slot = node.Slot(p.keys, query)
		if slot == len(p.keys) {
			return nil, 0
		}
		if p.children == nil {
			return p, slot
		}

		p = p.children[slot]
	}

	return nil, 0
}

// All yields all keys in ascending order. Do not mutate during iteration.
func (t *Tree[K]) All() (keys iter.Seq[K]) {
	return t.From(0)
}

// From yields keys at or above start in order. Do not mutate during iteration.
func (t *Tree[K]) From(start K) (keys iter.Seq[K]) {
	return func(yield func(K) bool) {
		var leaf, slot = t.seek(start)
		for ; leaf != nil; leaf = leaf.next {
			for _, key := range leaf.keys[slot:] {
				if !yield(key) {
					return
				}
			}

			slot = 0
		}
	}
}

// Scan copies up to len(dst) keys at or above start in ascending order.
func (t *Tree[K]) Scan(start K, dst []K) (count int) {
	var leaf, slot = t.seek(start)
	for ; leaf != nil && count < len(dst); leaf = leaf.next {
		count += copy(dst[count:], leaf.keys[slot:])
		slot = 0
	}

	return count
}
