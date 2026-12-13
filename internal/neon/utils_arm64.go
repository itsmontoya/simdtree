//go:build !purego

package neon

import "unsafe"

// Available reports whether this build can execute the ARM64 NEON kernels.
const Available = true

// Slot returns the number of separators strictly below query in a sorted node.
func Slot[K key](keys []K, query K) (slot int) {
	var data = unsafe.Pointer(unsafe.SliceData(keys))
	if unsafe.Sizeof(query) == 4 {
		return slot32(data, len(keys), uint32(query))
	}

	return slot64(data, len(keys), uint64(query))
}

// LowerBound searches a breadth-first slab of nodes with exactly width lanes each.
// Length counts the live keys, which may leave padding at the end of the final node.
func LowerBound[K key](keys []K, length, width, nodes int, query K) (value K, ok bool) {
	if useSlotTraversal {
		return lowerBoundBySlot(keys, length, width, nodes, query)
	}
	if nodes == 0 {
		return value, false
	}

	var data = unsafe.Pointer(unsafe.SliceData(keys))
	if unsafe.Sizeof(query) == 4 {
		var narrow, found = lowerBound32(data, length, width, nodes, uint32(query))
		return K(narrow), found
	}

	var wide, found = lowerBound64(data, length, width, nodes, uint64(query))
	return K(wide), found
}

//go:noescape
func slot32(keys unsafe.Pointer, length int, query uint32) (slot int)

//go:noescape
func slot64(keys unsafe.Pointer, length int, query uint64) (slot int)

//go:noescape
func slotSplit32(keys unsafe.Pointer, length int, query uint32) (slot int)

//go:noescape
func slotSplit64(keys unsafe.Pointer, length int, query uint64) (slot int)

//go:noescape
func lowerBound32(keys unsafe.Pointer, length, width, nodes int, query uint32) (value uint32, ok bool)

//go:noescape
func lowerBound64(keys unsafe.Pointer, length, width, nodes int, query uint64) (value uint64, ok bool)
