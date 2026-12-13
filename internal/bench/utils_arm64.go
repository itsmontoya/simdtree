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
