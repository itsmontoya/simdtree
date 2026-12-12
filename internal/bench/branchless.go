package bench

import "math/bits"

func newBranchless[K key](keys []K) (s *branchless[K]) {
	return (*branchless[K])(newSorted(keys))
}

type branchless[K key] sorted[K]

func (s *branchless[K]) lowerBound(query K) (value K, ok bool) {
	var rank = s.lowerBoundRank(query)
	if rank == len(s.keys) {
		return value, false
	}

	return s.keys[rank], true
}

func (s *branchless[K]) lowerBoundRank(query K) (rank int) {
	if len(s.keys) == 0 {
		return 0
	}

	// The lower-bound rank stays in [base, base+remaining]. Shrinking
	// remaining by the same amount on either side leaves one final check.
	var base int
	for remaining := len(s.keys); remaining > 1; {
		var half = remaining / 2
		var middle = base + half
		// The unsigned borrow is one exactly when the key is below query.
		var _, below = bits.Sub64(uint64(s.keys[middle]), uint64(query), 0)
		base += half & -int(below)
		remaining -= half
	}

	var _, below = bits.Sub64(uint64(s.keys[base]), uint64(query), 0)
	return base + int(below)
}

func (s *branchless[K]) scan(start K, dst []K) (count int) {
	return copy(dst, s.keys[s.lowerBoundRank(start):])
}

func (s *branchless[K]) footprint() (f footprint) {
	return (*sorted[K])(s).footprint()
}
