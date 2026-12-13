//go:build !arm64 || purego

package neon

// Available reports whether this build can execute the ARM64 NEON kernels.
const Available = false

// Slot returns the number of separators strictly below query in a sorted node.
func Slot[K key](keys []K, query K) (slot int) {
	for i, key := range keys {
		if key >= query {
			return i
		}
	}

	return len(keys)
}

// LowerBound searches a breadth-first slab of nodes with exactly width lanes each.
// Length counts the live keys, which may leave padding at the end of the final node.
func LowerBound[K key](keys []K, length, width, nodes int, query K) (value K, ok bool) {
	return lowerBoundBySlot(keys, length, width, nodes, query)
}
