//go:build !purego

package bench

import "unsafe"

const nativeEytzinger = true

func searchEytzingerNative[K key](keys []K, query K, prefetch uint) (node uint) {
	var data = unsafe.Pointer(&keys[0])
	var n = uint(len(keys) - 1)
	if unsafe.Sizeof(query) == 4 {
		return eytzingerSearch32(data, n, prefetch, uint32(query))
	}

	return eytzingerSearch64(data, n, prefetch, uint64(query))
}

//go:noescape
func eytzingerSearch32(data unsafe.Pointer, n, prefetch uint, query uint32) (node uint)

//go:noescape
func eytzingerSearch64(data unsafe.Pointer, n, prefetch uint, query uint64) (node uint)

// The common root requires no gather. Leave incomplete query vectors to Slot.
func rootSlots[K key](keys, queries, slots []K) (count int) {
	var item K
	var lanes = 16 / int(unsafe.Sizeof(item))
	for ; count+lanes <= len(queries); count += lanes {
		var data = unsafe.Pointer(&keys[0])
		var src = unsafe.Pointer(&queries[count])
		var dst = unsafe.Pointer(&slots[count])
		switch lanes {
		case 4:
			root32(data, src, dst, len(keys))
		default:
			root64(data, src, dst, len(keys))
		}
	}
	return count
}

//go:noescape
func root32(data, src, dst unsafe.Pointer, length int)

//go:noescape
func root64(data, src, dst unsafe.Pointer, length int)
