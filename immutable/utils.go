package immutable

import (
	"errors"
	"math"
	"unsafe"

	"github.com/itsmontoya/simdtree/internal/node"
)

var (
	// ErrInvalidWidth indicates that a node width is outside [1, 128].
	ErrInvalidWidth = node.ErrInvalidWidth
	// ErrUnsortedKeys indicates repeated or descending input keys.
	ErrUnsortedKeys = errors.New("simdtree: keys must be strictly increasing")
	// ErrTreeTooLarge indicates that the padded key array exceeds the integer size limit.
	ErrTreeTooLarge = errors.New("simdtree: key array size exceeds integer limit")
)

func treeNodes[K Key](length, width int) (nodes int, err error) {
	switch {
	case width < 1 || width > node.MaxWidth:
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
