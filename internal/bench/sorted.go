package bench

import (
	"slices"
	"unsafe"
)

func newSorted[K key](keys []K) (s *sorted[K]) {
	s = &sorted[K]{keys: make([]K, len(keys))}
	copy(s.keys, keys)
	return s
}

type sorted[K key] struct {
	keys []K
}

func (s *sorted[K]) lowerBound(query K) (value K, ok bool) {
	var rank, _ = slices.BinarySearch(s.keys, query)
	if rank == len(s.keys) {
		return value, false
	}

	return s.keys[rank], true
}

func (s *sorted[K]) scan(start K, dst []K) (count int) {
	var rank, _ = slices.BinarySearch(s.keys, start)
	return copy(dst, s.keys[rank:])
}

func (s *sorted[K]) footprint() (f footprint) {
	var item K
	f.bytes = uint64(unsafe.Sizeof(*s)) + uint64(cap(s.keys))*uint64(unsafe.Sizeof(item))
	return f
}
