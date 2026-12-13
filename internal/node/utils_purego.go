//go:build !arm64 || purego

package node

import "slices"

// Slot returns the number of separators strictly below query in a sorted node.
func Slot[K Key](keys []K, query K) (slot int) {
	slot, _ = slices.BinarySearch(keys, query)
	return slot
}
