//go:build !purego

package node

import "unsafe"

// Slot returns the number of separators strictly below query in a sorted node.
func Slot[K Key](keys []K, query K) (slot int) {
	var data = unsafe.Pointer(unsafe.SliceData(keys))
	if unsafe.Sizeof(query) == 4 {
		return slot32(data, len(keys), uint32(query))
	}

	return slot64(data, len(keys), uint64(query))
}

//go:noescape
func slot32(keys unsafe.Pointer, length int, query uint32) (slot int)

//go:noescape
func slot64(keys unsafe.Pointer, length int, query uint64) (slot int)
