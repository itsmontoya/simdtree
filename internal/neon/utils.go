// Package neon supplies unsigned NEON lower-bound kernels.
package neon

type key interface {
	~uint32 | ~uint64
}

func lowerBoundBySlot[K key](keys []K, length, width, nodes int, query K) (value K, ok bool) {
	for node := 0; node < nodes; {
		var offset = node * width
		var live = keys[offset:min(offset+width, length)]
		var slot = Slot(live, query)
		if slot < len(live) {
			value, ok = live[slot], true
			if value == query {
				return value, true
			}
		}

		node = node*(width+1) + 1 + slot
	}

	return value, ok
}
