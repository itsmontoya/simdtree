// Package simdtree preserves the original API for the immutable index.
// New callers can import github.com/itsmontoya/simdtree/immutable directly.
package simdtree

import "github.com/itsmontoya/simdtree/immutable"

var (
	// ErrInvalidWidth indicates that a node width is outside [1, 128].
	ErrInvalidWidth = immutable.ErrInvalidWidth
	// ErrUnsortedKeys indicates repeated or descending input keys.
	ErrUnsortedKeys = immutable.ErrUnsortedKeys
	// ErrTreeTooLarge indicates that the padded key array exceeds the integer size limit.
	ErrTreeTooLarge = immutable.ErrTreeTooLarge
)

// NewTree builds an immutable index from strictly increasing keys.
func NewTree[K Key](sorted []K, width int) (t *Tree[K], err error) {
	return immutable.NewTree(sorted, width)
}

// Tree is the original name for immutable.Tree.
type Tree[K Key] = immutable.Tree[K]
