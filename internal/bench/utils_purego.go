//go:build !arm64 || purego

package bench

const nativeEytzinger = false

func searchEytzingerNative[K key](keys []K, query K, _ uint) (node uint) {
	return searchEytzingerGo(keys, query)
}

func rootSlots[K key](keys, queries, slots []K) (count int) {
	return 0
}
